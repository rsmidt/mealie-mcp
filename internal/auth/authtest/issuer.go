// Package authtest provides an in-process OpenID Connect issuer for tests.
package authtest

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

type Issuer struct {
	*httptest.Server
	// JWKSRequests counts requests to the key set endpoint.
	JWKSRequests atomic.Int32
	// FailJWKS makes the key set endpoint answer with HTTP 503.
	FailJWKS atomic.Bool

	mu    sync.Mutex
	key   *rsa.PrivateKey
	keyID string
}

func NewIssuer(t *testing.T) *Issuer {
	t.Helper()
	iss := &Issuer{key: NewKey(t), keyID: "k1"}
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
		iss.JWKSRequests.Add(1)
		if iss.FailJWKS.Load() {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		iss.mu.Lock()
		defer iss.mu.Unlock()
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
			{Key: &iss.key.PublicKey, KeyID: iss.keyID, Algorithm: "RS256", Use: "sig"},
		}})
	})
	iss.Server = httptest.NewServer(mux)
	t.Cleanup(iss.Close)
	return iss
}

func NewKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// Rotate replaces the issuer's signing key.
func (i *Issuer) Rotate(t *testing.T, keyID string) {
	key := NewKey(t)
	i.mu.Lock()
	defer i.mu.Unlock()
	i.key, i.keyID = key, keyID
}

// Claims returns claims for a valid access token issued to clientID for audience.
func (i *Issuer) Claims(audience, clientID, scope string) map[string]any {
	return map[string]any{
		"iss":   i.URL,
		"sub":   "user-1",
		"aud":   []string{audience},
		"azp":   clientID,
		"exp":   time.Now().Add(5 * time.Minute).Unix(),
		"iat":   time.Now().Unix(),
		"scope": scope,
		"email": "user@example.test",
	}
}

func (i *Issuer) Sign(t *testing.T, claims map[string]any) string {
	t.Helper()
	i.mu.Lock()
	key, kid := i.key, i.keyID
	i.mu.Unlock()
	return SignWith(t, key, kid, claims)
}

func SignWith(t *testing.T, key *rsa.PrivateKey, keyID string, claims map[string]any) string {
	t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", keyID))
	if err != nil {
		t.Fatal(err)
	}
	tok, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		t.Fatal(err)
	}
	return tok
}
