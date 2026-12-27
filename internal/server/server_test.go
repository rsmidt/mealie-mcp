package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rsmidt/mealie-mcp/internal/auth"
	"github.com/rsmidt/mealie-mcp/internal/auth/authtest"
	"github.com/rsmidt/mealie-mcp/internal/mealie"
	"github.com/rsmidt/mealie-mcp/internal/mealie/mealietest"
	"github.com/rsmidt/mealie-mcp/internal/tools"
	"github.com/rsmidt/mealie-mcp/internal/upload"
)

type fixture struct {
	url     string
	issuer  *authtest.Issuer
	logs    *syncBuffer
	handler http.Handler
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func setup(t *testing.T) *fixture {
	t.Helper()
	iss := authtest.NewIssuer(t)
	m := mealietest.New(t)
	logs := &syncBuffer{}

	var handler http.Handler
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { handler.ServeHTTP(w, r) }))
	t.Cleanup(srv.Close)

	verifier, err := auth.NewVerifier(context.Background(), iss.URL, srv.URL+"/mcp", []string{"claude"}, slog.New(slog.NewJSONHandler(logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	handler, err = New(Options{
		ResourceURL: srv.URL + "/mcp",
		Issuer:      iss.URL,
		Verifier:    verifier,
		Mealie:      mealie.NewClient(m.URL, mealietest.Token),
		Logger:      slog.New(slog.NewJSONHandler(logs, nil)),
		Version:     "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{url: srv.URL, issuer: iss, logs: logs, handler: handler}
}

func (f *fixture) token(t *testing.T, scope string) string {
	return f.issuer.Sign(t, f.issuer.Claims(f.url+"/mcp", "claude", scope))
}

func post(t *testing.T, url string, header map[string]string, body string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

const toolsList = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`

func TestChallenge(t *testing.T) {
	f := setup(t)
	resp := post(t, f.url+"/mcp", nil, toolsList)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d, want 401", resp.StatusCode)
	}
	want := `resource_metadata="` + f.url + `/.well-known/oauth-protected-resource/mcp"`
	if h := resp.Header.Get("WWW-Authenticate"); !strings.Contains(h, want) || !strings.Contains(h, `scope="mealie:read"`) {
		t.Fatalf("WWW-Authenticate %q", h)
	}
}

func TestProtectedResourceMetadata(t *testing.T) {
	f := setup(t)
	for _, path := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp"} {
		resp, err := http.Get(f.url + path)
		if err != nil {
			t.Fatal(err)
		}
		var md struct {
			Resource             string   `json:"resource"`
			AuthorizationServers []string `json:"authorization_servers"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&md)
		_ = resp.Body.Close()
		if md.Resource != f.url+"/mcp" || len(md.AuthorizationServers) != 1 || md.AuthorizationServers[0] != f.issuer.URL {
			t.Fatalf("%s: unexpected metadata %+v", path, md)
		}
	}
}

func TestInsufficientScope(t *testing.T) {
	f := setup(t)
	resp := post(t, f.url+"/mcp", map[string]string{"Authorization": "Bearer " + f.token(t, "openid")}, toolsList)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(resp.Header.Get("WWW-Authenticate"), "insufficient_scope") {
		t.Fatalf("status %d, WWW-Authenticate %q", resp.StatusCode, resp.Header.Get("WWW-Authenticate"))
	}
}

func TestCrossOriginBrowserRequestRejected(t *testing.T) {
	f := setup(t)
	resp := post(t, f.url+"/mcp", map[string]string{
		"Authorization":  "Bearer " + f.token(t, "mealie:read"),
		"Origin":         "https://evil.example",
		"Sec-Fetch-Site": "cross-site",
	}, toolsList)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status %d, want 403", resp.StatusCode)
	}
}

type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}

func TestCurrentProtocolClient(t *testing.T) {
	f := setup(t)
	transport := &mcp.StreamableClientTransport{
		Endpoint:   f.url + "/mcp",
		HTTPClient: &http.Client{Transport: bearer(f.token(t, "mealie:read"))},
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(context.Background(), transport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	if v := cs.InitializeResult().ProtocolVersion; v != "2026-07-28" {
		t.Fatalf("negotiated %s, want 2026-07-28", v)
	}

	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "search_recipes", Arguments: map[string]any{"query": "gnocchi"}})
	if err != nil || res.IsError {
		t.Fatalf("call failed: %v %v", err, res)
	}
	if !strings.Contains(f.logs.String(), `"sub":"user-1"`) || !strings.Contains(f.logs.String(), `"tool":"search_recipes"`) {
		t.Fatalf("tool call not logged with subject: %s", f.logs)
	}
}

// The confirmation round trip spans two independent HTTP requests.
func TestDeleteConfirmationOverHTTP(t *testing.T) {
	f := setup(t)
	transport := &mcp.StreamableClientTransport{
		Endpoint:   f.url + "/mcp",
		HTTPClient: &http.Client{Transport: bearer(f.token(t, "mealie:read mealie:write"))},
	}
	asked := false
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, &mcp.ClientOptions{
		ElicitationHandler: func(context.Context, *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
			asked = true
			return &mcp.ElicitResult{Action: "accept"}, nil
		},
	}).Connect(context.Background(), transport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()

	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "delete_recipe", Arguments: map[string]any{"recipe": "creamy-spinach-gnocchi"}})
	if err != nil || res.IsError || !asked {
		t.Fatalf("asked=%v err=%v result=%v", asked, err, res)
	}
	if !strings.Contains(f.logs.String(), `"outcome":"input_required"`) {
		t.Fatalf("confirmation round not logged as such: %s", f.logs)
	}
}

// Clients that predate the 2026-07-28 revision still initialize and send their version header.
func TestLegacyProtocolClient(t *testing.T) {
	f := setup(t)
	auth := "Bearer " + f.token(t, "mealie:read")
	init := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"legacy","version":"1"}}}`
	resp := post(t, f.url+"/mcp", map[string]string{"Authorization": auth}, init)
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"protocolVersion":"2025-06-18"`) {
		t.Fatalf("initialize: %d %s", resp.StatusCode, body)
	}

	resp = post(t, f.url+"/mcp", map[string]string{"Authorization": auth, "MCP-Protocol-Version": "2025-06-18"}, toolsList)
	body, _ = io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"name":"get_recipe"`) {
		t.Fatalf("tools/list: %d %s", resp.StatusCode, body)
	}
}

func TestLimiter(t *testing.T) {
	l := newLimiter()
	for range callBurst {
		if !l.allow("a") {
			t.Fatal("burst denied")
		}
	}
	if l.allow("a") {
		t.Fatal("call beyond burst allowed")
	}
	if !l.allow("b") {
		t.Fatal("other subject limited")
	}
}

const createFood = `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"create_food","arguments":{"name":"Leek"}}}`

func TestWriteToolNeedsWriteScope(t *testing.T) {
	f := setup(t)
	resp := post(t, f.url+"/mcp", map[string]string{"Authorization": "Bearer " + f.token(t, "mealie:read")}, createFood)
	h := resp.Header.Get("WWW-Authenticate")
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(h, `error="insufficient_scope"`) || !strings.Contains(h, `scope="mealie:read mealie:write"`) {
		t.Fatalf("status %d, WWW-Authenticate %q", resp.StatusCode, h)
	}

	if !strings.Contains(f.logs.String(), `"msg":"asked for the write scope","tool":"create_food"`) {
		t.Fatalf("refused call not logged: %s", f.logs)
	}

	resp = post(t, f.url+"/mcp", map[string]string{"Authorization": "Bearer " + f.token(t, "mealie:write")}, createFood)
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || strings.Contains(string(b), `"isError":true`) {
		t.Fatalf("write scope: %d %s", resp.StatusCode, b)
	}
	if !strings.Contains(f.logs.String(), `"arguments":"{\"name\":\"Leek\"}"`) {
		t.Fatalf("write call not audit-logged with arguments: %s", f.logs)
	}
}

// The tool middleware enforces the scope even when a request slips past the HTTP check.
func TestToolMiddlewareEnforcesWriteScope(t *testing.T) {
	s := mcp.NewServer(&mcp.Implementation{Name: "test"}, nil)
	links, err := upload.NewSigner("https://mcp.example.test/mcp")
	if err != nil {
		t.Fatal(err)
	}
	tools.Register(s, mealie.NewClient(mealietest.New(t).URL, mealietest.Token), links)
	s.AddReceivingMiddleware(observe(slog.New(slog.NewTextHandler(io.Discard, nil)), newLimiter()))
	st, ct := mcp.NewInMemoryTransports()
	if _, err := s.Connect(t.Context(), st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "c"}, nil).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()

	res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "create_food", Arguments: map[string]any{"name": "Leek"}})
	if err != nil || !res.IsError || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "mealie:write") {
		t.Fatalf("want scope error, got %v %v", err, res)
	}
}

// The link from get_recipe_image_upload_link opens without a bearer token.
func TestUploadLinkOverHTTP(t *testing.T) {
	f := setup(t)
	getLink := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_recipe_image_upload_link","arguments":{"recipe":"` + mealietest.RecipeID + `"}}}`
	resp := post(t, f.url+"/mcp", map[string]string{"Authorization": "Bearer " + f.token(t, "mealie:read")}, getLink)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("read scope: status %d, want 403", resp.StatusCode)
	}

	resp = post(t, f.url+"/mcp", map[string]string{"Authorization": "Bearer " + f.token(t, "mealie:write")}, getLink)
	var rpc struct {
		Result struct {
			StructuredContent struct {
				URL string `json:"url"`
			} `json:"structuredContent"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rpc); err != nil {
		t.Fatal(err)
	}
	link := rpc.Result.StructuredContent.URL
	if !strings.HasPrefix(link, f.url+"/recipe-image/") {
		t.Fatalf("link %q", link)
	}
	page, err := http.Get(link)
	if err != nil {
		t.Fatal(err)
	}
	_ = page.Body.Close()
	if page.StatusCode != http.StatusOK {
		t.Fatalf("upload page: %d", page.StatusCode)
	}
}
