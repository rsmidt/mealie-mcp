package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

const (
	ScopeRead  = "mealie:read"
	ScopeWrite = "mealie:write"
)

var rejected = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "mealie_mcp_auth_rejected_total",
	Help: "Access tokens rejected, by reason.",
}, []string{"reason"})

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
func NewVerifier(ctx context.Context, issuer, audience string, allowedClients []string, log *slog.Logger) (sdkauth.TokenVerifier, error) {
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, fmt.Errorf("discovering %s: %w", issuer, err)
	}
	var discovery struct {
		JWKSURL string `json:"jwks_uri"`
	}
	if err := provider.Claims(&discovery); err != nil {
		return nil, err
	}
	keys := newKeySet(discovery.JWKSURL)
	if _, err := keys.get(ctx, false); err != nil {
		return nil, err
	}
	v := oidc.NewVerifier(issuer, keys, &oidc.Config{SkipClientIDCheck: true})

	reject := func(reason string, err error) error {
		rejected.WithLabelValues(reason).Inc()
		level := slog.LevelDebug
		if reason == "audience" || reason == "client" {
			level = slog.LevelWarn
		}
		log.Log(context.Background(), level, "access token rejected", "reason", reason, "err", err)
		return sdkauth.ErrInvalidToken
	}

	return func(ctx context.Context, raw string, _ *http.Request) (*sdkauth.TokenInfo, error) {
		// Checked first so that an unreachable issuer surfaces as a server error instead of
		// telling the client its token is invalid.
		if _, err := keys.VerifySignature(ctx, raw); err != nil {
			if errors.Is(err, errKeyFetch) {
				log.Error("cannot verify access tokens", "err", err)
				return nil, err
			}
			return nil, reject("signature", err)
		}
		tok, err := v.Verify(ctx, raw)
		if err != nil {
			return nil, reject("invalid", err)
		}
		if !slices.Contains(tok.Audience, audience) {
			return nil, reject("audience", fmt.Errorf("audience %v does not contain %s", tok.Audience, audience))
		}
		var c claims
		if err := tok.Claims(&c); err != nil {
			return nil, reject("invalid", err)
		}
		if !slices.Contains(allowedClients, c.AZP) {
			return nil, reject("client", fmt.Errorf("client %q is not allowed", c.AZP))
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
