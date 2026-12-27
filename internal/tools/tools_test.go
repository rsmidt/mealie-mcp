package tools_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rsmidt/mealie-mcp/internal/mealie"
	"github.com/rsmidt/mealie-mcp/internal/mealie/mealietest"
	"github.com/rsmidt/mealie-mcp/internal/tools"
)

// testLinker returns links that show what they were made for.
type testLinker struct{}

func (testLinker) Link(slug, name, sub string) (string, time.Time) {
	return "https://mcp.example.test/recipe-image/" + slug + "?sub=" + sub, time.Date(2026, 12, 27, 12, 15, 0, 0, time.UTC)
}

func connect(t *testing.T) (*mcp.ClientSession, *mealietest.Server) {
	t.Helper()
	return connectWith(t, nil, nil)
}

func connectWith(t *testing.T, opts *mcp.ClientOptions, sessionOpts *mcp.ClientSessionOptions) (*mcp.ClientSession, *mealietest.Server) {
	t.Helper()
	ctx := context.Background()
	m := mealietest.New(t)
	s := mcp.NewServer(&mcp.Implementation{Name: "test"}, nil)
	tools.Register(s, mealie.NewClient(m.URL, mealietest.Token), testLinker{})

	st, ct := mcp.NewInMemoryTransports()
	if _, err := s.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "client"}, opts).Connect(ctx, ct, sessionOpts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs, m
}

func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (*mcp.CallToolResult, string) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	b, _ := json.Marshal(res.StructuredContent)
	return res, string(b)
}

func TestReadTools(t *testing.T) {
	cs, _ := connect(t)
	tests := []struct {
		tool string
		args map[string]any
		want string
	}{
		{"search_recipes", map[string]any{"query": "gnocchi"}, `"slug":"creamy-spinach-gnocchi"`},
		{"search_recipes", map[string]any{"categories": []string{"Main Course"}}, `"slug":"creamy-spinach-gnocchi"`},
		{"get_recipe", map[string]any{"recipe": mealietest.RecipeID}, `"display":"250 g Gnocchi (fresh)"`},
		{"get_recipe", map[string]any{"recipe": "creamy-spinach-gnocchi"}, `"title":"Tip"`},
		{"match_foods", map[string]any{"query": "spinach"}, `"aliases":[{"name":"baby spinach"}]`},
		{"match_units", map[string]any{"query": "g"}, `"abbreviation":"g"`},
		{"list_categories", nil, `"slug":"main-course"`},
		{"list_tags", nil, `{"items":[]}`},
		{"list_tools", nil, `"name":"Pan"`},
		{"get_mealplan", map[string]any{"start_date": "2026-12-14", "end_date": "2026-12-20"}, `"entryType":"dinner"`},
		{"list_shopping_lists", nil, `"name":"Groceries"`},
		{"get_shopping_list", map[string]any{"id": "l1"}, `"display":"2 Spinach"`},
	}
	for _, tt := range tests {
		t.Run(tt.tool, func(t *testing.T) {
			res, out := call(t, cs, tt.tool, tt.args)
			if res.IsError {
				t.Fatalf("tool error: %v", res.Content)
			}
			if !strings.Contains(out, tt.want) {
				t.Fatalf("output %s does not contain %s", out, tt.want)
			}
		})
	}
}

func TestToolErrors(t *testing.T) {
	cs, m := connect(t)
	tests := []struct {
		tool string
		args map[string]any
		want string
	}{
		{"get_recipe", map[string]any{"recipe": "does-not-exist"}, "recipe not found"},
		{"get_recipe", map[string]any{"recipe": "../users/self"}, "invalid recipe id"},
		{"get_mealplan", map[string]any{"start_date": "14.12.2026", "end_date": "2026-12-20"}, "YYYY-MM-DD"},
		{"get_mealplan", map[string]any{"start_date": "2026-01-01", "end_date": "2026-12-31"}, "at most 62 days"},
		{"get_shopping_list", map[string]any{"id": "missing"}, "shopping list not found"},
		{"search_recipes", map[string]any{"categories": []string{"Dinner"}}, `unknown category "Dinner"`},
	}
	for _, tt := range tests {
		t.Run(tt.tool+" "+tt.want, func(t *testing.T) {
			res, _ := call(t, cs, tt.tool, tt.args)
			if !res.IsError {
				t.Fatal("want tool error")
			}
			if text := res.Content[0].(*mcp.TextContent).Text; !strings.Contains(text, tt.want) {
				t.Fatalf("error %q does not contain %q", text, tt.want)
			}
		})
	}
	if r := m.LastRequest(); strings.Contains(r.URL.Path, "users") {
		t.Fatalf("path traversal reached mealie: %s", r.URL.Path)
	}
}

func TestToolsAreAnnotated(t *testing.T) {
	cs, _ := connect(t)
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range res.Tools {
		if tool.Annotations == nil || tool.Annotations.Title == "" || tool.OutputSchema == nil {
			t.Errorf("%s: missing title annotation or output schema", tool.Name)
		}
	}
}

func TestSearchFiltersRequireAll(t *testing.T) {
	cs, m := connect(t)
	res, _ := call(t, cs, "search_recipes", map[string]any{"categories": []string{"main-course"}})
	if res.IsError {
		t.Fatalf("tool error: %v", res.Content)
	}
	q := m.LastRequest().URL.Query()
	if q.Get("categories") != "main-course" || q.Get("requireAllCategories") != "true" {
		t.Fatalf("unexpected query %v", q)
	}
}
