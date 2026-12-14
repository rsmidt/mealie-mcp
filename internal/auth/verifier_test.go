package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
)

const resource = "https://mcp.example.test/mcp"

type issuer struct {
	*httptest.Server
	key *rsa.PrivateKey
}

func newIssuer(t *testing.T) *issuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	iss := &issuer{key: key}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                iss.URL,
			"jwks_uri":                              iss.URL + "/jwks",
			"authorization_endpoint":                iss.URL + "/authorize",
			"token_endpoint":                        iss.URL + "/token",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"}}})
	})
	iss.Server = httptest.NewServer(mux)
	t.Cleanup(iss.Close)
	return iss
}

func (i *issuer) sign(t *testing.T, key *rsa.PrivateKey, claims map[string]any) string {
	t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", "k1"))
	if err != nil {
		t.Fatal(err)
	}
	tok, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestVerifier(t *testing.T) {
	iss := newIssuer(t)
	otherKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	verify, err := NewVerifier(context.Background(), iss.URL, resource, []string{"claude"})
	if err != nil {
		t.Fatal(err)
	}

	valid := func() map[string]any {
		return map[string]any{
			"iss":   iss.URL,
			"sub":   "user-1",
			"aud":   []string{resource},
			"azp":   "claude",
			"exp":   time.Now().Add(5 * time.Minute).Unix(),
			"iat":   time.Now().Unix(),
			"scope": "openid mealie:write",
		}
	}
	with := func(k string, v any) map[string]any {
		c := valid()
		if v == nil {
			delete(c, k)
		} else {
			c[k] = v
		}
		return c
	}

	tests := []struct {
		name   string
		key    *rsa.PrivateKey
		claims map[string]any
		ok     bool
	}{
		{"valid", iss.key, valid(), true},
		{"audience is the client id", iss.key, with("aud", "claude"), false},
		{"foreign issuer", iss.key, with("iss", "https://evil.test"), false},
		{"expired", iss.key, with("exp", time.Now().Add(-time.Minute).Unix()), false},
		{"unknown client", iss.key, with("azp", "other"), false},
		{"missing azp", iss.key, with("azp", nil), false},
		{"wrong signing key", otherKey, valid(), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info, err := verify(context.Background(), iss.sign(t, tt.key, tt.claims), nil)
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

func TestVerifierRejectsUnsignedToken(t *testing.T) {
	iss := newIssuer(t)
	verify, err := NewVerifier(context.Background(), iss.URL, resource, []string{"claude"})
	if err != nil {
		t.Fatal(err)
	}
	unsigned := "eyJhbGciOiJub25lIn0.eyJzdWIiOiJ4In0."
	if _, err := verify(context.Background(), unsigned, nil); !errors.Is(err, sdkauth.ErrInvalidToken) {
		t.Fatalf("want ErrInvalidToken, got %v", err)
	}
}
