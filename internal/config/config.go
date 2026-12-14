package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
)

type Config struct {
	ListenAddr       string
	OpsAddr          string
	ResourceURL      string
	Issuer           string
	AllowedClientIDs []string
	MealieURL        string
	MealieToken      string
}

func Load() (*Config, error) {
	c := &Config{
		ListenAddr:       getenv("LISTEN_ADDR", ":8080"),
		OpsAddr:          getenv("OPS_ADDR", ":9090"),
		ResourceURL:      strings.TrimRight(os.Getenv("RESOURCE_URL"), "/"),
		Issuer:           os.Getenv("OIDC_ISSUER"),
		AllowedClientIDs: splitList(os.Getenv("OIDC_ALLOWED_CLIENT_IDS")),
		MealieURL:        strings.TrimRight(os.Getenv("MEALIE_URL"), "/"),
	}

	token, err := secret("MEALIE_TOKEN")
	if err != nil {
		return nil, err
	}
	c.MealieToken = token

	var errs []error
	for name, v := range map[string]string{
		"RESOURCE_URL": c.ResourceURL,
		"OIDC_ISSUER":  c.Issuer,
		"MEALIE_URL":   c.MealieURL,
		"MEALIE_TOKEN": c.MealieToken,
	} {
		if v == "" {
			errs = append(errs, fmt.Errorf("%s is required", name))
		}
	}
	if len(c.AllowedClientIDs) == 0 {
		errs = append(errs, errors.New("OIDC_ALLOWED_CLIENT_IDS is required"))
	}
	if c.ResourceURL != "" {
		if u, err := url.Parse(c.ResourceURL); err != nil || u.Scheme != "https" || u.Host == "" || u.Path == "" {
			errs = append(errs, errors.New("RESOURCE_URL must be an absolute https URL with a path, e.g. https://mcp.example.com/mcp"))
		}
	}
	return c, errors.Join(errs...)
}

// secret reads NAME, or the file named by NAME_FILE so Kubernetes secrets can be mounted as files.
func secret(name string) (string, error) {
	if path := os.Getenv(name + "_FILE"); path != "" {
		b, err := os.ReadFile(path) //nolint:gosec // the path is set by whoever deploys the server
		if err != nil {
			return "", fmt.Errorf("reading %s_FILE: %w", name, err)
		}
		return strings.TrimSpace(string(b)), nil
	}
	return os.Getenv(name), nil
}

func getenv(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func splitList(s string) []string {
	var out []string
	for _, f := range strings.Split(s, ",") {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}
