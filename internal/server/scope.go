package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"

	"github.com/rsmidt/mealie-mcp/internal/auth"
	"github.com/rsmidt/mealie-mcp/internal/tools"
)

// requireWriteScope answers calls to write tools from tokens without the write scope with
// 403 insufficient_scope (RFC 6750 section 3.1), which makes MCP clients ask the user for the
// additional scope. The tool middleware enforces the same rule on the parsed request; this
// check only exists to produce the HTTP challenge.
func requireWriteScope(log *slog.Logger, metadataURL string, next http.Handler) http.Handler {
	challenge := fmt.Sprintf(`Bearer error="insufficient_scope", scope="%s %s", resource_metadata="%s"`,
		auth.ScopeRead, auth.ScopeWrite, metadataURL)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := sdkauth.TokenInfoFromContext(r.Context())
		if r.Method != http.MethodPost || info == nil || slices.Contains(info.Scopes, auth.ScopeWrite) {
			next.ServeHTTP(w, r)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		if tool := writeToolCalled(body); tool != "" {
			toolCalls.WithLabelValues(tool, "forbidden").Inc()
			log.InfoContext(r.Context(), "asked for the write scope", "tool", tool, "sub", info.UserID, "client_id", info.Extra["client_id"])
			w.Header().Set("WWW-Authenticate", challenge)
			http.Error(w, "this tool requires the "+auth.ScopeWrite+" scope", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type rpcMessage struct {
	Method string `json:"method"`
	Params struct {
		Name string `json:"name"`
	} `json:"params"`
}

// writeToolCalled may disagree with the SDK's parser on crafted bodies (encoding/json matches keys
// case-insensitively); such requests miss the challenge but are still refused by the middleware.
func writeToolCalled(body []byte) string {
	var msgs []rpcMessage
	dec := json.NewDecoder(bytes.NewReader(body))
	if b := bytes.TrimSpace(body); len(b) > 0 && b[0] == '[' {
		_ = dec.Decode(&msgs)
	} else {
		var m rpcMessage
		_ = dec.Decode(&m)
		msgs = append(msgs, m)
	}
	for _, m := range msgs {
		if m.Method == "tools/call" && tools.IsWrite(m.Params.Name) {
			return m.Params.Name
		}
	}
	return ""
}
