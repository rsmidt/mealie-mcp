// Package server assembles the public HTTP handler: OAuth protected resource metadata
// and the bearer-token protected MCP endpoint.
package server

import (
	"log/slog"
	"net/http"
	"net/url"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"github.com/rsmidt/mealie-mcp/internal/auth"
	"github.com/rsmidt/mealie-mcp/internal/mealie"
	"github.com/rsmidt/mealie-mcp/internal/tools"
)

const maxRequestBytes = 4 << 20

type Options struct {
	ResourceURL string
	Issuer      string
	Verifier    sdkauth.TokenVerifier
	Mealie      *mealie.Client
	Logger      *slog.Logger
	Version     string
}

func New(o Options) (http.Handler, error) {
	resource, err := url.Parse(o.ResourceURL)
	if err != nil {
		return nil, err
	}

	s := mcp.NewServer(&mcp.Implementation{Name: "mealie-mcp", Title: "Mealie", Version: o.Version}, &mcp.ServerOptions{
		Instructions: "Tools for the recipes, meal plans and shopping lists in a Mealie instance.",
		Logger:       o.Logger,
	})
	tools.Register(s, o.Mealie)
	s.AddReceivingMiddleware(observe(o.Logger, newLimiter()))

	mcpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
		Logger:       o.Logger,
	})

	metadataURL := resource.Scheme + "://" + resource.Host + "/.well-known/oauth-protected-resource" + resource.Path
	protected := sdkauth.RequireBearerToken(o.Verifier, &sdkauth.RequireBearerTokenOptions{
		ResourceMetadataURL: metadataURL,
		Scopes:              []string{auth.ScopeRead},
	})
	metadata := sdkauth.ProtectedResourceMetadataHandler(&oauthex.ProtectedResourceMetadata{
		Resource:               o.ResourceURL,
		AuthorizationServers:   []string{o.Issuer},
		ScopesSupported:        []string{auth.ScopeRead, auth.ScopeWrite},
		BearerMethodsSupported: []string{"header"},
		ResourceName:           "Mealie",
	})

	mux := http.NewServeMux()
	// Clients probe both the path-suffixed and the root location (RFC 9728 section 3.1).
	mux.Handle("GET /.well-known/oauth-protected-resource", metadata)
	mux.Handle("GET /.well-known/oauth-protected-resource"+resource.Path, metadata)
	mux.Handle(resource.Path, http.NewCrossOriginProtection().Handler(protected(requireWriteScope(metadataURL, mcpHandler))))
	return http.MaxBytesHandler(mux, maxRequestBytes), nil
}
