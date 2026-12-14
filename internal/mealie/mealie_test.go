package mealie_test

import (
	"context"
	"errors"
	"testing"

	"github.com/rsmidt/mealie-mcp/internal/mealie"
	"github.com/rsmidt/mealie-mcp/internal/mealie/mealietest"
)

func TestParseVersion(t *testing.T) {
	for _, tt := range []struct {
		in        string
		supported bool
	}{
		{"v3.33.0", true},
		{"3.1.0", true},
		{"v2.8.0", true},
		{"v2.7.1", false},
		{"v1.12.0", false},
		{"nightly", true},
		{"develop", true},
	} {
		if got := mealie.ParseVersion(tt.in).AtLeast(mealie.MinVersion); got != tt.supported {
			t.Errorf("%s: supported = %v, want %v", tt.in, got, tt.supported)
		}
	}
}

func TestCheck(t *testing.T) {
	srv := mealietest.New(t)
	c := mealie.NewClient(srv.URL, mealietest.Token)

	status, err := c.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if status.Version.Raw != "v3.33.0" || status.User.Username != "mealie-mcp" || !status.User.CanOrganize {
		t.Fatalf("unexpected status %+v", status)
	}

	srv.Responses["GET /api/users/self"] = `{"username":"admin","admin":true}`
	if _, err := c.Check(context.Background()); !errors.Is(err, mealie.ErrAdminToken) {
		t.Fatalf("admin token: want ErrAdminToken, got %v", err)
	}

	srv.Responses["GET /api/app/about"] = `{"version":"v2.7.0"}`
	if _, err := c.Check(context.Background()); err == nil {
		t.Fatal("old version: want error")
	}
}

func TestRejectsUnsafeIDs(t *testing.T) {
	srv := mealietest.New(t)
	c := mealie.NewClient(srv.URL, mealietest.Token)
	for _, id := range []string{"", "..", "../users/self", "a/b", "a%2Fb", "a?b", "-leading"} {
		if _, err := c.Recipe(context.Background(), id); err == nil {
			t.Errorf("%q: want error", id)
		}
	}
	if r := srv.LastRequest(); r != nil {
		t.Fatalf("no request expected, got %s", r.URL)
	}
}

func TestAPIErrors(t *testing.T) {
	srv := mealietest.New(t)
	if _, err := mealie.NewClient(srv.URL, mealietest.Token).Recipe(context.Background(), "missing"); !errors.Is(err, mealie.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	var apiErr *mealie.APIError
	if _, err := mealie.NewClient(srv.URL, "wrong").Self(context.Background()); !errors.As(err, &apiErr) || apiErr.Status != 401 {
		t.Fatalf("want 401 APIError, got %v", err)
	}
}

func TestSearchRecipesQuery(t *testing.T) {
	srv := mealietest.New(t)
	c := mealie.NewClient(srv.URL, mealietest.Token)
	p, err := c.SearchRecipes(context.Background(), mealie.RecipeQuery{Search: "gnocchi", Categories: []string{"main-course"}, Page: 1, PerPage: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Items) != 1 || p.Items[0].Categories[0].Slug != "main-course" {
		t.Fatalf("unexpected page %+v", p)
	}
	q := srv.LastRequest().URL.Query()
	if q.Get("search") != "gnocchi" || q.Get("categories") != "main-course" || q.Get("perPage") != "20" {
		t.Fatalf("unexpected query %v", q)
	}
}
