// Package server assembles the public HTTP handler: OAuth protected resource metadata
// and the bearer-token protected MCP endpoint.
package server

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"github.com/rsmidt/mealie-mcp/internal/auth"
	"github.com/rsmidt/mealie-mcp/internal/mealie"
	"github.com/rsmidt/mealie-mcp/internal/tools"
	"github.com/rsmidt/mealie-mcp/internal/upload"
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

	// The SDK logs every stateless request as a session and warns about clients closing
	// subscriptions/listen streams; neither is worth a log line.
	sdkLog := slog.New(minLevel{o.Logger.Handler(), slog.LevelError})
	s := mcp.NewServer(&mcp.Implementation{Name: "mealie-mcp", Title: "Mealie", Version: o.Version}, &mcp.ServerOptions{
		Instructions: "Tools for the recipes, meal plans and shopping lists in a Mealie instance.",
		Logger:       sdkLog,
	})
	links, err := upload.NewSigner(o.ResourceURL)
	if err != nil {
		return nil, err
	}
	tools.Register(s, o.Mealie, links)
	s.AddReceivingMiddleware(observe(o.Logger, newLimiter()))

	mcpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, &mcp.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
		Logger:       sdkLog,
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
	mux.Handle(resource.Path, http.MaxBytesHandler(
		http.NewCrossOriginProtection().Handler(protected(requireWriteScope(o.Logger, metadataURL, mcpHandler))), maxRequestBytes))
	// Opened by the user in a browser: the signed link is the authorization. It limits its own body size.
	mux.Handle(upload.Pattern, http.NewCrossOriginProtection().Handler(upload.NewHandler(links, o.Mealie, o.Logger)))
	return mux, nil
}

type minLevel struct {
	slog.Handler
	level slog.Level
}

func (h minLevel) Enabled(ctx context.Context, l slog.Level) bool {
	return l >= h.level && h.Handler.Enabled(ctx, l)
}

func (h minLevel) WithAttrs(attrs []slog.Attr) slog.Handler {
	return minLevel{h.Handler.WithAttrs(attrs), h.level}
}

func (h minLevel) WithGroup(name string) slog.Handler {
	return minLevel{h.Handler.WithGroup(name), h.level}
}
