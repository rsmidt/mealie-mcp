package auth

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"

	"github.com/rsmidt/mealie-mcp/internal/auth/authtest"
)

const resource = "https://mcp.example.test/mcp"

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestVerifier(t *testing.T) {
	iss := authtest.NewIssuer(t)
	otherKey := authtest.NewKey(t)
	verify, err := NewVerifier(context.Background(), iss.URL, resource, []string{"claude"}, discard)
	if err != nil {
		t.Fatal(err)
	}

	with := func(k string, v any) map[string]any {
		c := iss.Claims(resource, "claude", "openid mealie:write")
		if v == nil {
			delete(c, k)
		} else {
			c[k] = v
		}
		return c
	}
	valid := iss.Claims(resource, "claude", "openid mealie:write")

	tests := []struct {
		name  string
		token string
		ok    bool
	}{
		{"valid", iss.Sign(t, valid), true},
		{"audience is the client id", iss.Sign(t, with("aud", "claude")), false},
		{"foreign issuer", iss.Sign(t, with("iss", "https://evil.test")), false},
		{"expired", iss.Sign(t, with("exp", time.Now().Add(-time.Minute).Unix())), false},
		{"unknown client", iss.Sign(t, with("azp", "other")), false},
		{"missing azp", iss.Sign(t, with("azp", nil)), false},
		{"wrong signing key", authtest.SignWith(t, otherKey, "k1", valid), false},
		{"unknown key id", authtest.SignWith(t, otherKey, "k9", valid), false},
		{"unsigned", "eyJhbGciOiJub25lIn0.eyJzdWIiOiJ4In0.", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info, err := verify(context.Background(), tt.token, nil)
			if !tt.ok {
				if !errors.Is(err, sdkauth.ErrInvalidToken) {
					t.Fatalf("want ErrInvalidToken, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if info.UserID != "user-1" || !slices.Contains(info.Scopes, ScopeRead) || !slices.Contains(info.Scopes, ScopeWrite) {
				t.Fatalf("unexpected token info %+v", info)
			}
		})
	}
}

func TestKeyRotationAndRefreshLimit(t *testing.T) {
	iss := authtest.NewIssuer(t)
	verify, err := NewVerifier(context.Background(), iss.URL, resource, []string{"claude"}, discard)
	if err != nil {
		t.Fatal(err)
	}
	fetches := iss.JWKSRequests.Load()

	forged := authtest.SignWith(t, authtest.NewKey(t), "k1", iss.Claims(resource, "claude", "mealie:read"))
	for range 20 {
		if _, err := verify(context.Background(), forged, nil); !errors.Is(err, sdkauth.ErrInvalidToken) {
			t.Fatalf("forged token: want ErrInvalidToken, got %v", err)
		}
	}
	if got := iss.JWKSRequests.Load() - fetches; got > 1 {
		t.Fatalf("forged tokens caused %d key fetches, want at most 1", got)
	}

}

func TestKeyRotation(t *testing.T) {
	iss := authtest.NewIssuer(t)
	keys := newKeySet(iss.URL + "/jwks")
	if _, err := keys.get(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	iss.Rotate(t, "k2")
	rotated := iss.Sign(t, iss.Claims(resource, "claude", "mealie:read"))

	if _, err := keys.VerifySignature(context.Background(), rotated); !errors.Is(err, errSignature) {
		t.Fatalf("within the refresh interval: want errSignature, got %v", err)
	}
	keys.attempted = keys.attempted.Add(-minKeyRefresh)
	if _, err := keys.VerifySignature(context.Background(), rotated); err != nil {
		t.Fatalf("after the refresh interval: %v", err)
	}
}

func TestIssuerUnavailable(t *testing.T) {
	iss := authtest.NewIssuer(t)
	iss.FailJWKS.Store(true)
	if _, err := NewVerifier(context.Background(), iss.URL, resource, []string{"claude"}, discard); !errors.Is(err, errKeyFetch) {
		t.Fatalf("want errKeyFetch at startup, got %v", err)
	}
}
