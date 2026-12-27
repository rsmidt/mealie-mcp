//go:build integration

package tools_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rsmidt/mealie-mcp/internal/mealie"
	"github.com/rsmidt/mealie-mcp/internal/tools"
	"github.com/rsmidt/mealie-mcp/internal/upload"
)

// TestAgainstMealie runs every tool against a fresh Mealie instance at MEALIE_URL that still has
// its default administrator, e.g. `docker run -p 9000:9000 ghcr.io/mealie-recipes/mealie`.
func TestAgainstMealie(t *testing.T) {
	base := os.Getenv("MEALIE_URL")
	if base == "" {
		t.Skip("MEALIE_URL not set")
	}
	token, listID := provision(t, base)

	s := mcp.NewServer(&mcp.Implementation{Name: "integration"}, nil)
	tools.Register(s, mealie.NewClient(base, token), testLinker{})
	st, ct := mcp.NewInMemoryTransports()
	if _, err := s.Connect(t.Context(), st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "c"}, nil).Connect(t.Context(), ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()

	run := func(name string, args map[string]any) map[string]any {
		t.Helper()
		res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if res.IsError {
			t.Fatalf("%s: %s", name, res.Content[0].(*mcp.TextContent).Text)
		}
		b, _ := json.Marshal(res.StructuredContent)
		var out map[string]any
		_ = json.Unmarshal(b, &out)
		return out
	}

	food := run("create_food", map[string]any{"name": "Leek", "plural_name": "Leeks", "aliases": []string{"porree"}})
	run("create_unit", map[string]any{"name": "bundle", "abbreviation": "bdl"})
	if foods := run("match_foods", map[string]any{"query": "Leek"})["foods"].([]any); len(foods) == 0 {
		t.Fatal("match_foods does not find the new food")
	}

	recipe := run("create_recipe", map[string]any{
		"name":         "Leek soup",
		"description":  "Integration test recipe.",
		"servings":     2,
		"total_time":   "30 minutes",
		"ingredients":  []any{map[string]any{"quantity": 1, "unit": "bdl", "food": "Porree", "note": "sliced"}, map[string]any{"note": "salt to taste"}},
		"instructions": []any{map[string]any{"title": "Cook", "text": "Simmer the leek."}},
		"notes":        []any{map[string]any{"title": "Tip", "text": "Add cream."}},
		"nutrition":    map[string]any{"calories": "320"},
		"tags":         []string{"Soup"},
	})
	id := recipe["id"].(string)
	ingredient := recipe["recipeIngredient"].([]any)[0].(map[string]any)
	if ingredient["food"].(map[string]any)["id"] != food["id"] || ingredient["unit"] == nil {
		t.Fatalf("ingredient not linked: %v", ingredient)
	}
	if display, _ := ingredient["display"].(string); !strings.Contains(display, "Leek") || !strings.Contains(display, "1") {
		t.Fatalf("amount and food not displayed: %q", display)
	}

	duplicate := run("create_recipe", map[string]any{"name": "Leek soup"})
	if duplicate["name"] == "Leek soup" || duplicate["id"] == id {
		t.Fatalf("duplicate name: %v", duplicate)
	}
	if ingredients, _ := duplicate["recipeIngredient"].([]any); len(ingredients) != 0 {
		t.Fatalf("placeholder ingredients kept: %v", ingredients)
	}
	run("delete_recipe", map[string]any{"recipe": duplicate["id"]})
	if recipe["nutrition"].(map[string]any)["calories"] != "320" || len(recipe["notes"].([]any)) != 1 || len(recipe["tags"].([]any)) != 1 {
		t.Fatalf("recipe fields missing: %v", recipe)
	}

	renamed := run("update_recipe", map[string]any{"recipe": id, "name": "Creamy leek soup"})
	if renamed["slug"] == recipe["slug"] || len(renamed["recipeIngredient"].([]any)) != 2 {
		t.Fatalf("rename did not keep the recipe intact: %v", renamed)
	}
	if found := run("search_recipes", map[string]any{"query": "leek", "tags": []string{"soup"}}); found["total"] != 1.0 {
		t.Fatalf("search: %v", found)
	}
	run("get_recipe", map[string]any{"recipe": renamed["slug"]})
	link := run("get_recipe_image_upload_link", map[string]any{"recipe": id})
	if !strings.Contains(link["url"].(string), "/recipe-image/"+renamed["slug"].(string)+"?") {
		t.Fatalf("upload link not for the current slug: %v", link)
	}
	uploadImage(t, base, token, id, renamed["slug"].(string))
	run("list_tags", nil)
	run("list_categories", nil)
	run("list_tools", nil)

	day := time.Now().Format(time.DateOnly)
	entry := run("add_mealplan_entry", map[string]any{"date": day, "entry_type": "dinner", "recipe": id})
	plan := run("get_mealplan", map[string]any{"start_date": day, "end_date": day})
	if len(plan["entries"].([]any)) != 1 {
		t.Fatalf("meal plan: %v", plan)
	}
	run("remove_mealplan_entry", map[string]any{"id": entry["id"]})

	list := run("add_shopping_items", map[string]any{"list": listID, "items": []any{
		map[string]any{"food": "leek", "quantity": 3}, map[string]any{"note": "kitchen roll"},
	}})
	items := list["listItems"].([]any)
	if len(items) != 2 {
		t.Fatalf("shopping items: %v", list)
	}
	itemID := items[0].(map[string]any)["id"].(string)
	list = run("check_shopping_items", map[string]any{"list": listID, "items": []string{itemID}})
	for _, it := range list["listItems"].([]any) {
		if m := it.(map[string]any); m["id"] == itemID && m["checked"] != true {
			t.Fatalf("item not checked: %v", m)
		}
	}
	run("remove_shopping_items", map[string]any{"list": listID, "items": []string{itemID}})
	list = run("add_recipe_to_shopping_list", map[string]any{"list": listID, "recipe": id})
	if !strings.Contains(fmt.Sprint(list["listItems"]), "Leek") {
		t.Fatalf("recipe ingredients not on the list: %v", list)
	}
	if lists := run("list_shopping_lists", nil)["lists"].([]any); len(lists) == 0 {
		t.Fatal("no shopping lists")
	}

	run("delete_recipe", map[string]any{"recipe": id})
	res, _ := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_recipe", Arguments: map[string]any{"recipe": id}})
	if !res.IsError {
		t.Fatal("recipe still exists after delete_recipe")
	}
}

// uploadImage sends a PNG through an upload link and checks that Mealie serves it.
func uploadImage(t *testing.T, base, token, id, slug string) {
	t.Helper()
	signer, err := upload.NewSigner("https://mcp.example.test/mcp")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(upload.Pattern, upload.NewHandler(signer, mealie.NewClient(base, token), slog.New(slog.NewTextHandler(io.Discard, nil))))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.RGBA{R: 200, G: 120, B: 40, A: 255}}, image.Point{}, draw.Src)
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	part, _ := w.CreateFormFile("image", "soup.png")
	if err := png.Encode(part, img); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()

	link, _ := signer.Link(slug, "Creamy leek soup", "")
	resp, err := http.Post(srv.URL+strings.TrimPrefix(link, "https://mcp.example.test"), w.FormDataContentType(), &form)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("upload: HTTP %d %s", resp.StatusCode, body)
	}

	resp, err = http.Get(base + "/api/media/recipes/" + id + "/images/original.webp")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("uploaded image not served: HTTP %d", resp.StatusCode)
	}
}

// provision waits for Mealie, creates a non-admin user with an API token, as the README
// recommends, and a shopping list for it.
func provision(t *testing.T, base string) (token, listID string) {
	t.Helper()
	ctx := t.Context()
	deadline := time.Now().Add(3 * time.Minute)
	for {
		resp, err := http.Get(base + "/api/app/about")
		if err == nil && resp.StatusCode == http.StatusOK {
			_ = resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("mealie at %s did not come up: %v", base, err)
		}
		time.Sleep(2 * time.Second)
	}

	admin := login(t, base, "changeme@example.com", "MyPassword")
	var self struct{ Group, Household string }
	api(t, ctx, base, admin, "GET", "/api/users/self", nil, &self)

	suffix := fmt.Sprint(time.Now().UnixNano())
	api(t, ctx, base, admin, "POST", "/api/admin/users", map[string]any{
		"username": "mcp" + suffix, "fullName": "MCP", "email": "mcp" + suffix + "@example.test", "password": "integration-" + suffix,
		"admin": false, "canOrganize": true, "group": self.Group, "household": self.Household,
	}, nil)
	user := login(t, base, "mcp"+suffix, "integration-"+suffix)

	var created struct{ Token string }
	api(t, ctx, base, user, "POST", "/api/users/api-tokens", map[string]string{"name": "mcp"}, &created)
	var list struct{ ID string }
	api(t, ctx, base, created.Token, "POST", "/api/households/shopping/lists", map[string]string{"name": "Integration"}, &list)
	return created.Token, list.ID
}

func login(t *testing.T, base, user, password string) string {
	t.Helper()
	resp, err := http.PostForm(base+"/api/auth/token", url.Values{"username": {user}, "password": {password}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tok); err != nil || tok.AccessToken == "" {
		t.Fatalf("login as %s: HTTP %d %v", user, resp.StatusCode, err)
	}
	return tok.AccessToken
}

func api(t *testing.T, ctx context.Context, base, token, method, path string, in, out any) {
	t.Helper()
	b, _ := json.Marshal(in)
	req, _ := http.NewRequestWithContext(ctx, method, base+path, bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		t.Fatalf("%s %s: HTTP %d", method, path, resp.StatusCode)
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
	}
}
