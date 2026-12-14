package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	tokenFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RESOURCE_URL", "https://mcp.example.test/mcp/")
	t.Setenv("OIDC_ISSUER", "https://login.example.test/")
	t.Setenv("OIDC_ALLOWED_CLIENT_IDS", "a, b,")
	t.Setenv("MEALIE_URL", "http://mealie:9000/")
	t.Setenv("MEALIE_TOKEN_FILE", tokenFile)

	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.MealieToken != "secret" || c.ResourceURL != "https://mcp.example.test/mcp" || c.MealieURL != "http://mealie:9000" ||
		len(c.AllowedClientIDs) != 2 || c.ListenAddr != ":8080" {
		t.Fatalf("unexpected config %+v", c)
	}
}

func TestLoadRequiresResourcePath(t *testing.T) {
	t.Setenv("RESOURCE_URL", "https://mcp.example.test/")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "with a path") {
		t.Fatalf("want path error, got %v", err)
	}
}

func TestLoadRejectsInvalid(t *testing.T) {
	t.Setenv("RESOURCE_URL", "http://mcp.example.test/mcp")
	_, err := Load()
	for _, want := range []string{"OIDC_ISSUER", "MEALIE_URL", "MEALIE_TOKEN", "OIDC_ALLOWED_CLIENT_IDS", "https"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error %v does not mention %s", err, want)
		}
	}
}
