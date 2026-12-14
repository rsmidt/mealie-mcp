// Package mealietest serves canned Mealie API responses for tests.
package mealietest

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

const Token = "mealie-test-token"

type Server struct {
	*httptest.Server
	// Responses maps "METHOD /path" to a JSON body; anything else is a 404.
	Responses map[string]string

	mu       sync.Mutex
	requests []Request
}

type Request struct {
	*http.Request
	Body string
}

func New(t *testing.T) *Server {
	t.Helper()
	s := &Server{Responses: Fixtures()}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	s.requests = append(s.requests, Request{r, string(body)})
	s.mu.Unlock()

	if r.Header.Get("Authorization") != "Bearer "+Token {
		http.Error(w, `{"detail":"Not authenticated"}`, http.StatusUnauthorized)
		return
	}
	resp, ok := s.Responses[r.Method+" "+r.URL.Path]
	if !ok {
		http.Error(w, `{"detail":"Not Found"}`, http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(resp))
}

// Find returns the last request with the given method and path.
func (s *Server) Find(method, path string) (Request, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.requests) - 1; i >= 0; i-- {
		if r := s.requests[i]; r.Method == method && r.URL.Path == path {
			return r, true
		}
	}
	return Request{}, false
}

// LastRequest returns the most recent request received.
func (s *Server) LastRequest() *http.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.requests) == 0 {
		return nil
	}
	return s.requests[len(s.requests)-1].Request
}

// Requests returns all requests received so far.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}
