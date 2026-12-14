package auth

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
)

const (
	ScopeRead  = "mealie:read"
	ScopeWrite = "mealie:write"
)

type claims struct {
	Subject string   `json:"sub"`
	Email   string   `json:"email"`
	AZP     string   `json:"azp"`
	Scope   string   `json:"scope"`
	SCP     []string `json:"scp"`
}

// NewVerifier validates access tokens issued by issuer for audience (the canonical MCP resource URL).
// The issuer's client-id audience check is replaced by an explicit audience and azp check because
// the token is meant for this resource, not for the OAuth client that requested it.
func NewVerifier(ctx context.Context, issuer, audience string, allowedClients []string) (sdkauth.TokenVerifier, error) {
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, fmt.Errorf("discovering %s: %w", issuer, err)
	}
	v := provider.Verifier(&oidc.Config{SkipClientIDCheck: true})

	return func(ctx context.Context, raw string, _ *http.Request) (*sdkauth.TokenInfo, error) {
		tok, err := v.Verify(ctx, raw)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", sdkauth.ErrInvalidToken, err)
		}
		if !slices.Contains(tok.Audience, audience) {
			return nil, fmt.Errorf("%w: audience mismatch", sdkauth.ErrInvalidToken)
		}
		var c claims
		if err := tok.Claims(&c); err != nil {
			return nil, fmt.Errorf("%w: %v", sdkauth.ErrInvalidToken, err)
		}
		if !slices.Contains(allowedClients, c.AZP) {
			return nil, fmt.Errorf("%w: client not allowed", sdkauth.ErrInvalidToken)
		}
		return &sdkauth.TokenInfo{
			Scopes:     expandScopes(append(strings.Fields(c.Scope), c.SCP...)),
			Expiration: tok.Expiry,
			UserID:     c.Subject,
			Extra:      map[string]any{"email": c.Email, "client_id": c.AZP},
		}, nil
	}, nil
}

func expandScopes(scopes []string) []string {
	if slices.Contains(scopes, ScopeWrite) && !slices.Contains(scopes, ScopeRead) {
		scopes = append(scopes, ScopeRead)
	}
	return scopes
}
