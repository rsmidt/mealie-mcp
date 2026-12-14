package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
)

const (
	minKeyRefresh = time.Minute
	fetchBackoff  = 5 * time.Second
)

var (
	errKeyFetch  = errors.New("fetching the issuer's signing keys failed")
	errSignature = errors.New("invalid signature")
	signingAlgs  = []jose.SignatureAlgorithm{jose.RS256, jose.RS384, jose.RS512, jose.ES256, jose.ES384, jose.ES512, jose.PS256, jose.PS384, jose.PS512, jose.EdDSA}
)

// keySet verifies JWT signatures against the issuer's JWKS. Unlike oidc.RemoteKeySet it refetches
// the keys at most once per minKeyRefresh, so a stream of forged tokens cannot become a stream of
// requests to the issuer, and it tells fetch failures apart from bad signatures.
type keySet struct {
	url    string
	client *http.Client

	mu        sync.Mutex
	keys      []jose.JSONWebKey
	attempted time.Time
	lastErr   error
}

func newKeySet(url string) *keySet {
	return &keySet{url: url, client: &http.Client{Timeout: 10 * time.Second}}
}

func (k *keySet) VerifySignature(ctx context.Context, raw string) ([]byte, error) {
	jws, err := jose.ParseSignedCompact(raw, signingAlgs)
	if err != nil || len(jws.Signatures) != 1 {
		return nil, errSignature
	}
	kid := jws.Signatures[0].Header.KeyID

	keys, err := k.get(ctx, false)
	if err != nil {
		return nil, err
	}
	if payload, ok := verifyWith(jws, keys, kid); ok {
		return payload, nil
	}
	// The issuer may have rotated its keys.
	if keys, err = k.get(ctx, true); err != nil {
		return nil, err
	}
	if payload, ok := verifyWith(jws, keys, kid); ok {
		return payload, nil
	}
	return nil, errSignature
}

func verifyWith(jws *jose.JSONWebSignature, keys []jose.JSONWebKey, kid string) ([]byte, bool) {
	for _, key := range keys {
		if kid != "" && key.KeyID != kid {
			continue
		}
		if payload, err := jws.Verify(&key); err == nil {
			return payload, true
		}
	}
	return nil, false
}

func (k *keySet) get(ctx context.Context, refresh bool) ([]jose.JSONWebKey, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	since := time.Since(k.attempted)
	if k.keys != nil && (!refresh || since < minKeyRefresh) {
		return k.keys, nil
	}
	if k.keys == nil && k.lastErr != nil && since < fetchBackoff {
		return nil, k.lastErr
	}
	k.attempted = time.Now()
	keys, err := k.fetch(ctx)
	if err != nil {
		k.lastErr = err
		if k.keys != nil {
			return k.keys, nil
		}
		return nil, err
	}
	k.keys, k.lastErr = keys, nil
	return keys, nil
}

func (k *keySet) fetch(ctx context.Context) ([]jose.JSONWebKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, k.url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := k.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errKeyFetch, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: HTTP %d", errKeyFetch, resp.StatusCode)
	}
	var set jose.JSONWebKeySet
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&set); err != nil {
		return nil, fmt.Errorf("%w: %w", errKeyFetch, err)
	}
	return set.Keys, nil
}
