// Package mealietest serves canned Mealie API responses for tests.
package mealietest

import (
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
	requests []*http.Request
}

func New(t *testing.T) *Server {
	t.Helper()
	s := &Server{Responses: Fixtures()}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.requests = append(s.requests, r)
	s.mu.Unlock()

	if r.Header.Get("Authorization") != "Bearer "+Token {
		http.Error(w, `{"detail":"Not authenticated"}`, http.StatusUnauthorized)
		return
	}
	body, ok := s.Responses[r.Method+" "+r.URL.Path]
	if !ok {
		http.Error(w, `{"detail":"Not Found"}`, http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(body))
}

// LastRequest returns the most recent request received.
func (s *Server) LastRequest() *http.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.requests) == 0 {
		return nil
	}
	return s.requests[len(s.requests)-1]
}
