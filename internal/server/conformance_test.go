//go:build conformance

package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"

	"github.com/rsmidt/mealie-mcp/internal/auth"
)

const conformanceVersion = "0.1.16" // renovate: datasource=npm depName=@modelcontextprotocol/conformance

// The suite's other server scenarios call its own demo tools, or features this server does
// not offer (logging, completions, resources, server-sent event streams).
var conformanceScenarios = []string{
	"server-initialize",
	"ping",
	"tools-list",
	"prompts-list",
	"dns-rebinding-protection",
}

// TestConformance runs the MCP conformance suite (npx @modelcontextprotocol/conformance)
// against the server. The suite cannot authenticate, so a proxy adds a valid token.
func TestConformance(t *testing.T) {
	f := setup(t)
	token := f.token(t, auth.ScopeRead+" "+auth.ScopeWrite)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+token)
		f.handler.ServeHTTP(w, r)
	}))
	t.Cleanup(proxy.Close)

	for _, scenario := range conformanceScenarios {
		t.Run(scenario, func(t *testing.T) {
			cmd := exec.Command("npx", "-y", "@modelcontextprotocol/conformance@"+conformanceVersion,
				"server", "--url", proxy.URL+"/mcp", "--scenario", scenario)
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			if err := cmd.Run(); err != nil {
				t.Error(err)
			}
		})
	}
}
