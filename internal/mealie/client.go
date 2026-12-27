// Package mealie is a client for the subset of the Mealie REST API (v2.8 and later) that the tools need.
package mealie

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const maxResponseBytes = 4 << 20

var requests = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "mealie_mcp_mealie_requests_total",
	Help: "Requests sent to the Mealie API, by method and status code.",
}, []string{"method", "code"})

// idPattern matches Mealie UUIDs and slugs. Identifiers are interpolated into URL paths, so
// anything else (dots, slashes, encoded characters) is rejected before a request is made.
var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,199}$`)

var (
	ErrNotFound    = errors.New("not found")
	errUnreachable = errors.New("mealie is unreachable, try again later")
)

type APIError struct {
	Status int
	Body   string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("mealie returned HTTP %d: %s", e.Status, e.Body)
}

type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

func NewClient(baseURL, token string) *Client {
	return &Client{
		baseURL: baseURL,
		token:   token,
		http: &http.Client{
			Timeout:   15 * time.Second,
			Transport: promhttp.InstrumentRoundTripperCounter(requests, http.DefaultTransport),
		},
	}
}

func validID(kind, id string) error {
	if !idPattern.MatchString(id) {
		return fmt.Errorf("invalid %s %q", kind, id)
	}
	return nil
}

func (c *Client) get(ctx context.Context, path string, q url.Values, out any) error {
	return c.do(ctx, http.MethodGet, path, q, nil, out)
}

// do sends body as JSON and decodes the response into out, if out is not nil.
func (c *Client) do(ctx context.Context, method, path string, q url.Values, body, out any) error {
	if body == nil {
		return c.send(ctx, method, path, q, "", nil, out)
	}
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return c.send(ctx, method, path, q, "application/json", bytes.NewReader(b), out)
}

// send sends body with the given content type and decodes the JSON response into out, if out is not nil.
func (c *Client) send(ctx context.Context, method, path string, q url.Values, contentType string, body io.Reader, out any) error {
	u := c.baseURL + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		// The error names Mealie's internal address, which tool results must not reveal.
		slog.WarnContext(ctx, "mealie request failed", "method", method, "path", path, "err", err)
		return errUnreachable
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return &APIError{Status: resp.StatusCode, Body: string(b)}
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(out); err != nil {
		return fmt.Errorf("decoding mealie response: %w", err)
	}
	return nil
}
