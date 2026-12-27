package upload

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rsmidt/mealie-mcp/internal/mealie"
	"github.com/rsmidt/mealie-mcp/internal/mealie/mealietest"
)

const imagePath = "/api/recipes/creamy-spinach-gnocchi/image"

// png is the start of a PNG file, enough for content sniffing.
var png = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01")

type fixture struct {
	signer *Signer
	mealie *mealietest.Server
	srv    *httptest.Server
	now    time.Time
}

func setup(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{now: time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC), mealie: mealietest.New(t)}
	s, err := NewSigner("https://mcp.example.test/mcp")
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return f.now }
	f.signer = s
	mux := http.NewServeMux()
	mux.Handle(Pattern, NewHandler(s, mealie.NewClient(f.mealie.URL, mealietest.Token), slog.New(slog.NewTextHandler(io.Discard, nil))))
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

// link returns the path of a new link for the fixture recipe.
func (f *fixture) link(t *testing.T) string {
	t.Helper()
	u, _ := f.signer.Link("creamy-spinach-gnocchi", "Creamy Spinach Gnocchi", "user-1")
	path, ok := strings.CutPrefix(u, "https://mcp.example.test")
	if !ok || !strings.HasPrefix(path, "/recipe-image/") {
		t.Fatalf("link %q", u)
	}
	return path
}

func (f *fixture) get(t *testing.T, path string) (int, string) {
	t.Helper()
	resp, err := http.Get(f.srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func (f *fixture) post(t *testing.T, path string, img []byte) (int, string) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, _ := w.CreateFormFile("image", "photo.jpg") // the name and type the browser sends are ignored
	_, _ = part.Write(img)
	_ = w.Close()
	resp, err := http.Post(f.srv.URL+path, w.FormDataContentType(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func (f *fixture) uploads() int {
	n := 0
	for _, r := range f.mealie.Requests() {
		if r.Method == "PUT" && r.URL.Path == imagePath {
			n++
		}
	}
	return n
}

func TestLinkVerifies(t *testing.T) {
	f := setup(t)
	u, exp := f.signer.Link("creamy-spinach-gnocchi", "Creamy Spinach Gnocchi", "user-1")
	if !exp.Equal(f.now.Add(TTL)) {
		t.Fatalf("expiry %v", exp)
	}
	token := u[strings.LastIndex(u, "/")+1:]
	c, err := f.signer.verify(token)
	if err != nil || c.Slug != "creamy-spinach-gnocchi" || c.Sub != "user-1" || c.Name != "Creamy Spinach Gnocchi" {
		t.Fatalf("verify: %+v %v", c, err)
	}

	payload, sig, _ := strings.Cut(token, ".")
	forged := enc([]byte(`{"s":"other-recipe","e":9999999999,"j":"x"}`))
	other, _ := NewSigner("https://mcp.example.test/mcp")
	for name, tok := range map[string]string{
		"tampered payload": forged + "." + sig,
		"foreign key":      payload + "." + enc(other.mac(payload)),
		"no signature":     payload,
		"garbage":          "a.b",
	} {
		if _, err := f.signer.verify(tok); !errors.Is(err, errInvalid) {
			t.Errorf("%s: want errInvalid, got %v", name, err)
		}
	}

	f.now = f.now.Add(TTL)
	if _, err := f.signer.verify(token); !errors.Is(err, errExpired) {
		t.Fatalf("want errExpired, got %v", err)
	}
}

func TestLinkTruncatesLongNames(t *testing.T) {
	f := setup(t)
	u, _ := f.signer.Link("x", strings.Repeat("ä", 500), "")
	c, err := f.signer.verify(u[strings.LastIndex(u, "/")+1:])
	if err != nil || len([]rune(c.Name)) != maxNameRunes {
		t.Fatalf("name %q, %v", c.Name, err)
	}
}

func TestUploadPage(t *testing.T) {
	f := setup(t)
	status, body := f.get(t, f.link(t))
	if status != http.StatusOK || !strings.Contains(body, "Creamy Spinach Gnocchi") || !strings.Contains(body, `type="file"`) {
		t.Fatalf("%d %s", status, body)
	}
	if status, _ := f.get(t, "/recipe-image/nonsense"); status != http.StatusNotFound {
		t.Fatalf("invalid link: %d", status)
	}
}

func TestUploadSendsImageToMealie(t *testing.T) {
	f := setup(t)
	link := f.link(t)
	status, body := f.post(t, link, png)
	if status != http.StatusOK || !strings.Contains(body, "image was changed") {
		t.Fatalf("%d %s", status, body)
	}
	r, ok := f.mealie.Find("PUT", imagePath)
	if !ok {
		t.Fatal("no upload to Mealie")
	}
	_, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	form, err := multipart.NewReader(strings.NewReader(r.Body), params["boundary"]).ReadForm(1 << 20)
	if err != nil {
		t.Fatal(err)
	}
	if ext := form.Value["extension"]; len(ext) != 1 || ext[0] != "png" {
		t.Fatalf("extension %v", ext)
	}
	file, _ := form.File["image"][0].Open()
	if b, _ := io.ReadAll(file); !bytes.Equal(b, png) {
		t.Fatalf("image %q", b)
	}

	// Single use.
	if status, body := f.post(t, link, png); status != http.StatusGone || !strings.Contains(body, "already been used") {
		t.Fatalf("second use: %d %s", status, body)
	}
	if status, _ := f.get(t, link); status != http.StatusGone {
		t.Fatalf("page after use: %d", status)
	}
	if n := f.uploads(); n != 1 {
		t.Fatalf("%d uploads", n)
	}
}

func TestUploadRejects(t *testing.T) {
	f := setup(t)
	link := f.link(t)
	if status, _ := f.post(t, link, []byte("just some text")); status != http.StatusUnsupportedMediaType {
		t.Fatalf("text file: %d", status)
	}
	if status, _ := f.post(t, link, append(bytes.Clone(png), make([]byte, MaxBytes)...)); status != http.StatusRequestEntityTooLarge {
		t.Fatalf("large file: %d", status)
	}
	if status, _ := f.post(t, link, nil); status != http.StatusBadRequest {
		t.Fatalf("empty file: %d", status)
	}
	f.now = f.now.Add(TTL)
	if status, _ := f.post(t, link, png); status != http.StatusGone {
		t.Fatalf("expired: %d", status)
	}
	if n := f.uploads(); n != 0 {
		t.Fatalf("%d uploads reached Mealie", n)
	}
}

func TestFailedUploadKeepsLink(t *testing.T) {
	f := setup(t)
	link := f.link(t)
	delete(f.mealie.Responses, "PUT "+imagePath) // Mealie answers 404
	if status, body := f.post(t, link, png); status != http.StatusNotFound || !strings.Contains(body, "no longer exists") {
		t.Fatalf("%d %s", status, body)
	}
	f.mealie.Responses["PUT "+imagePath] = `{"image":"abce"}`
	if status, _ := f.post(t, link, png); status != http.StatusOK {
		t.Fatalf("retry: %d", status)
	}
}
