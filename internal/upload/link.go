// Package upload lets a user replace a recipe's image through a short-lived, single-use link,
// so the image never has to pass through the model as a tool argument.
package upload

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	// TTL is how long a link stays valid.
	TTL = 15 * time.Minute
	// Pattern is the route of the upload page.
	Pattern = "/recipe-image/{token}"

	maxNameRunes = 80
)

var (
	errInvalid = errors.New("invalid link")
	errExpired = errors.New("expired link")
)

// claims is what a link grants: one upload of an image for one recipe, until Exp.
type claims struct {
	Slug  string `json:"s"`
	Name  string `json:"n"`
	Sub   string `json:"u,omitempty"`
	Exp   int64  `json:"e"`
	Nonce string `json:"j"`
}

// Signer creates and checks upload links.
//
// ponytail: the key is random per process, so a restart invalidates open links and a second
// replica would reject the first one's links; load a shared key from a secret to run more than one.
type Signer struct {
	key    []byte
	origin string
	now    func() time.Time
}

// NewSigner returns a signer for links on the origin of resourceURL.
func NewSigner(resourceURL string) (*Signer, error) {
	u, err := url.Parse(resourceURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("invalid resource URL %q", resourceURL)
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	return &Signer{key: key, origin: u.Scheme + "://" + u.Host, now: time.Now}, nil
}

// Link returns an upload link for the recipe with the given slug, and when it expires.
// sub is the OAuth subject the link is issued to, for the audit log.
func (s *Signer) Link(slug, name, sub string) (string, time.Time) {
	exp := s.now().Add(TTL).Truncate(time.Second)
	if r := []rune(name); len(r) > maxNameRunes {
		name = string(r[:maxNameRunes-1]) + "…"
	}
	nonce := make([]byte, 12)
	_, _ = rand.Read(nonce)
	payload, _ := json.Marshal(claims{Slug: slug, Name: name, Sub: sub, Exp: exp.Unix(), Nonce: enc(nonce)})
	p := enc(payload)
	return s.origin + strings.Replace(Pattern, "{token}", p+"."+enc(s.mac(p)), 1), exp
}

func (s *Signer) verify(token string) (claims, error) {
	p, sig, ok := strings.Cut(token, ".")
	if !ok {
		return claims{}, errInvalid
	}
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(got, s.mac(p)) {
		return claims{}, errInvalid
	}
	payload, err := base64.RawURLEncoding.DecodeString(p)
	if err != nil {
		return claims{}, errInvalid
	}
	var c claims
	if err := json.Unmarshal(payload, &c); err != nil || c.Slug == "" || c.Nonce == "" {
		return claims{}, errInvalid
	}
	if s.now().Unix() >= c.Exp {
		return c, errExpired
	}
	return c, nil
}

func (s *Signer) mac(payload string) []byte {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte(payload))
	return m.Sum(nil)
}

func enc(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }
