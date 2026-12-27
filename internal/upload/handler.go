package upload

import (
	"context"
	"errors"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"github.com/rsmidt/mealie-mcp/internal/mealie"
)

const (
	// MaxBytes is the largest image accepted.
	MaxBytes = 10 << 20
	// Slow mobile connections need longer than the server's default timeouts for a large photo.
	uploadDeadline = 3 * time.Minute
)

var uploads = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "mealie_mcp_image_uploads_total",
	Help: "Recipe image uploads (POSTs to upload links), by outcome.",
}, []string{"outcome"})

// extensions maps the sniffed content types Mealie can store to the extension it expects.
var extensions = map[string]string{"image/jpeg": "jpg", "image/png": "png", "image/webp": "webp"}

// Uploader stores a recipe image; *mealie.Client implements it.
type Uploader interface {
	UploadRecipeImage(ctx context.Context, slug, ext string, img []byte) error
}

type Handler struct {
	signer *Signer
	mealie Uploader
	log    *slog.Logger

	mu   sync.Mutex
	used map[string]int64 // nonce -> expiry, kept until the link would have expired anyway
	busy map[string]bool
}

// NewHandler serves the upload page at Pattern. The signed token in the path is the only
// authorization, so the handler must not be put behind the bearer token check.
func NewHandler(s *Signer, u Uploader, log *slog.Logger) *Handler {
	return &Handler{signer: s, mealie: u, log: log, used: map[string]int64{}, busy: map[string]bool{}}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	hdr := w.Header()
	hdr.Set("Cache-Control", "no-store")
	hdr.Set("Referrer-Policy", "same-origin")
	hdr.Set("X-Content-Type-Options", "nosniff")
	hdr.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")

	c, err := h.signer.verify(r.PathValue("token"))
	switch {
	case errors.Is(err, errExpired):
		h.fail(w, r, c, http.StatusGone, "expired", "This link has expired. Ask for a new one.")
		return
	case err != nil:
		h.fail(w, r, c, http.StatusNotFound, "invalid_link", "This upload link is not valid.")
		return
	case h.isUsed(c.Nonce):
		h.fail(w, r, c, http.StatusGone, "used", "This link has already been used. Ask for a new one to change the image again.")
		return
	}

	switch r.Method {
	case http.MethodGet, http.MethodHead:
		render(w, http.StatusOK, page{Name: c.Name, Form: true})
	case http.MethodPost:
		h.upload(w, r, c)
	default:
		w.Header().Set("Allow", "GET, HEAD, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (h *Handler) upload(w http.ResponseWriter, r *http.Request, c claims) {
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(uploadDeadline))
	_ = rc.SetWriteDeadline(time.Now().Add(uploadDeadline + 30*time.Second))

	if !h.claim(c.Nonce) {
		h.fail(w, r, c, http.StatusConflict, "busy", "An upload with this link is already in progress.")
		return
	}
	ok := false
	defer func() { h.release(c, ok) }()

	img, err := readImage(w, r)
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge) || errors.Is(err, errTooLarge):
		h.fail(w, r, c, http.StatusRequestEntityTooLarge, "too_large", "The image is larger than 10 MB. Choose a smaller one.")
		return
	case err != nil:
		h.fail(w, r, c, http.StatusBadRequest, "bad_request", "No image was received. Choose a photo and try again.")
		return
	}
	ext, known := extensions[http.DetectContentType(img)]
	if !known {
		h.fail(w, r, c, http.StatusUnsupportedMediaType, "bad_image", "This file is not a JPEG, PNG or WebP image.")
		return
	}

	err = h.mealie.UploadRecipeImage(r.Context(), c.Slug, ext, img)
	switch {
	case errors.Is(err, mealie.ErrNotFound):
		h.fail(w, r, c, http.StatusNotFound, "not_found", "The recipe no longer exists.")
		return
	case err != nil:
		h.log.WarnContext(r.Context(), "recipe image upload failed", "sub", c.Sub, "slug", c.Slug, "err", err)
		h.fail(w, r, c, http.StatusBadGateway, "mealie_error", "Mealie did not accept the image. Try again or choose another one.")
		return
	}
	ok = true
	uploads.WithLabelValues("ok").Inc()
	h.log.InfoContext(r.Context(), "recipe image uploaded", "sub", c.Sub, "slug", c.Slug, "bytes", len(img), "type", ext)
	render(w, http.StatusOK, page{Name: c.Name, Done: true})
}

var errTooLarge = errors.New("image too large")

// readImage returns the first file in the multipart form, streaming it so nothing is
// written to disk (the container's root file system is read-only).
func readImage(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxBytes+64<<10) // room for the form's own fields
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, err
	}
	for {
		p, err := mr.NextPart()
		if err != nil {
			return nil, err // io.EOF: no file in the form
		}
		if p.FormName() != "image" || p.FileName() == "" {
			continue
		}
		img, err := io.ReadAll(io.LimitReader(p, MaxBytes+1))
		if err != nil {
			return nil, err
		}
		if len(img) > MaxBytes {
			return nil, errTooLarge
		}
		if len(img) == 0 {
			return nil, io.EOF
		}
		return img, nil
	}
}

func (h *Handler) isUsed(nonce string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, used := h.used[nonce]
	return used
}

func (h *Handler) claim(nonce string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, used := h.used[nonce]; used || h.busy[nonce] {
		return false
	}
	h.busy[nonce] = true
	return true
}

// release ends an upload; a successful one uses the link up, a failed one leaves it for a retry.
func (h *Handler) release(c claims, ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.busy, c.Nonce)
	if !ok {
		return
	}
	now := h.signer.now().Unix()
	for n, exp := range h.used {
		if exp <= now {
			delete(h.used, n)
		}
	}
	h.used[c.Nonce] = c.Exp
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, c claims, status int, outcome, msg string) {
	if r.Method == http.MethodPost {
		uploads.WithLabelValues(outcome).Inc()
		h.log.InfoContext(r.Context(), "recipe image upload rejected", "sub", c.Sub, "slug", c.Slug, "outcome", outcome)
	}
	render(w, status, page{Name: c.Name, Error: msg, Form: status == http.StatusRequestEntityTooLarge ||
		status == http.StatusUnsupportedMediaType || status == http.StatusBadRequest || status == http.StatusBadGateway})
}

type page struct {
	Name  string
	Error string
	Form  bool
	Done  bool
}

func render(w http.ResponseWriter, status int, p page) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = tmpl.Execute(w, p)
}

var tmpl = template.Must(template.New("page").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<title>{{if .Name}}Image for {{.Name}}{{else}}Recipe image{{end}}</title>
<style>
body { font: 16px/1.5 system-ui, sans-serif; max-width: 28rem; margin: 3rem auto; padding: 0 1rem; color: #222; }
@media (prefers-color-scheme: dark) { body { background: #181818; color: #eee; } }
h1 { font-size: 1.3rem; }
.error { color: #c62828; }
.done { color: #2e7d32; }
input[type=file] { display: block; margin: 1rem 0; }
button { font: inherit; padding: .5rem 1.2rem; }
</style>
</head>
<body>
<h1>{{if .Name}}Image for “{{.Name}}”{{else}}Recipe image{{end}}</h1>
{{if .Done}}<p class="done">The image was changed. You can close this page.</p>{{end}}
{{if .Error}}<p class="error">{{.Error}}</p>{{end}}
{{if .Form}}
<form method="post" enctype="multipart/form-data">
<label for="image">Choose a photo (JPEG, PNG or WebP, up to 10 MB). It replaces the recipe's current image.</label>
<input id="image" name="image" type="file" accept="image/jpeg,image/png,image/webp" required>
<button type="submit">Upload</button>
</form>
{{end}}
</body>
</html>
`))
