package tools_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rsmidt/mealie-mcp/internal/mealie/mealietest"
	"github.com/rsmidt/mealie-mcp/internal/tools"
)

func mustSucceed(t *testing.T, res *mcp.CallToolResult) {
	t.Helper()
	if res.IsError {
		t.Fatalf("tool error: %s", res.Content[0].(*mcp.TextContent).Text)
	}
}

func mustFail(t *testing.T, res *mcp.CallToolResult, want string) {
	t.Helper()
	if !res.IsError {
		t.Fatal("want tool error")
	}
	if text := res.Content[0].(*mcp.TextContent).Text; !strings.Contains(text, want) {
		t.Fatalf("error %q does not contain %q", text, want)
	}
}

func body(t *testing.T, m *mealietest.Server, method, path string) map[string]any {
	t.Helper()
	r, ok := m.Find(method, path)
	if !ok {
		t.Fatalf("no %s %s request", method, path)
	}
	var b map[string]any
	if err := json.Unmarshal([]byte(r.Body), &b); err != nil {
		t.Fatalf("%s %s body: %v", method, path, err)
	}
	return b
}

func TestCreateRecipe(t *testing.T) {
	cs, m := connect(t)
	res, _ := call(t, cs, "create_recipe", map[string]any{
		"name":         "Creamy spinach gnocchi",
		"servings":     2,
		"ingredients":  []any{map[string]any{"quantity": 250, "unit": "g", "food": "gnocchi", "note": "fresh"}, map[string]any{"food": "baby spinach"}},
		"instructions": []any{map[string]any{"title": "Fry", "text": "Fry the gnocchi."}},
		"categories":   []string{"Main course"},
		"tags":         []string{"Quick"},
	})
	mustSucceed(t, res)

	put := body(t, m, "PUT", "/api/recipes/"+mealietest.RecipeID)
	ingredients := put["recipeIngredient"].([]any)
	first := ingredients[0].(map[string]any)
	if first["food"].(map[string]any)["id"] != "f2" || first["unit"].(map[string]any)["id"] != "u1" || first["note"] != "fresh" {
		t.Fatalf("first ingredient not linked: %v", first)
	}
	if ingredients[1].(map[string]any)["food"].(map[string]any)["id"] != "f1" {
		t.Fatalf("alias not resolved: %v", ingredients[1])
	}
	if put["recipeCategory"].([]any)[0].(map[string]any)["id"] != "c1" || put["tags"].([]any)[0].(map[string]any)["id"] != "tag1" {
		t.Fatalf("organizers not linked: %v %v", put["recipeCategory"], put["tags"])
	}
	if put["recipeServings"] != 2.0 || put["settings"] == nil {
		t.Fatalf("fields lost: %v", put)
	}
}

func TestCreateRecipeWithUnknownNamesChangesNothing(t *testing.T) {
	cs, m := connect(t)
	res, _ := call(t, cs, "create_recipe", map[string]any{
		"name":        "Tomato soup",
		"ingredients": []any{map[string]any{"food": "Tomato", "unit": "can"}},
		"categories":  []string{"Soup"},
		"tags":        []string{"Quick"},
	})
	mustFail(t, res, `food "Tomato", unit "can", category "Soup"`)
	for _, path := range []string{"/api/recipes", "/api/organizers/tags"} {
		if _, ok := m.Find("POST", path); ok {
			t.Errorf("unexpected POST %s", path)
		}
	}
}

func TestUpdateRecipeKeepsOtherFields(t *testing.T) {
	cs, m := connect(t)
	res, _ := call(t, cs, "update_recipe", map[string]any{"recipe": "creamy-spinach-gnocchi", "description": "Now with lemon."})
	mustSucceed(t, res)
	put := body(t, m, "PUT", "/api/recipes/"+mealietest.RecipeID)
	if put["description"] != "Now with lemon." || len(put["recipeIngredient"].([]any)) != 2 || put["settings"] == nil {
		t.Fatalf("unexpected update %v", put)
	}
}

func TestDeleteRecipe(t *testing.T) {
	cs, m := connect(t)
	res, out := call(t, cs, "delete_recipe", map[string]any{"recipe": "creamy-spinach-gnocchi"})
	mustSucceed(t, res)
	if _, ok := m.Find("DELETE", "/api/recipes/"+mealietest.RecipeID); !ok || !strings.Contains(out, "Creamy spinach gnocchi") {
		t.Fatalf("recipe not deleted by ID: %s", out)
	}
}

func TestDeleteRecipeAsksForConfirmation(t *testing.T) {
	for _, action := range []string{"accept", "decline", "cancel"} {
		t.Run(action, func(t *testing.T) {
			var asked string
			cs, m := connectWith(t, &mcp.ClientOptions{
				ElicitationHandler: func(_ context.Context, req *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
					asked = req.Params.Message
					return &mcp.ElicitResult{Action: action}, nil
				},
			}, nil)
			res, _ := call(t, cs, "delete_recipe", map[string]any{"recipe": "creamy-spinach-gnocchi"})
			if !strings.Contains(asked, "Creamy spinach gnocchi") {
				t.Fatalf("asked %q", asked)
			}
			_, deleted := m.Find("DELETE", "/api/recipes/"+mealietest.RecipeID)
			if action == "accept" {
				mustSucceed(t, res)
				if !deleted {
					t.Fatal("recipe not deleted")
				}
				return
			}
			mustFail(t, res, "not deleted")
			if deleted {
				t.Fatal("recipe deleted without confirmation")
			}
		})
	}
}

// Before 2026-07-28 the server could only ask with a request of its own, which a stateless
// server cannot receive an answer to.
func TestDeleteRecipeDoesNotAskOlderClients(t *testing.T) {
	cs, m := connectWith(t, &mcp.ClientOptions{
		ElicitationHandler: func(context.Context, *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
			t.Error("asked for confirmation")
			return &mcp.ElicitResult{Action: "decline"}, nil
		},
	}, &mcp.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
	res, _ := call(t, cs, "delete_recipe", map[string]any{"recipe": "creamy-spinach-gnocchi"})
	mustSucceed(t, res)
	if _, ok := m.Find("DELETE", "/api/recipes/"+mealietest.RecipeID); !ok {
		t.Fatal("recipe not deleted")
	}
}

func TestImportRejectsNonWebURLs(t *testing.T) {
	cs, m := connect(t)
	for _, u := range []string{"file:///etc/passwd", "javascript:alert(1)", "example.com/recipe", "ftp://example.com/x"} {
		res, _ := call(t, cs, "import_recipe_from_url", map[string]any{"url": u})
		mustFail(t, res, "http or https")
	}
	res, _ := call(t, cs, "import_recipe_from_url", map[string]any{"url": "https://example.com/recipe"})
	mustSucceed(t, res)
	if b := body(t, m, "POST", "/api/recipes/create/url"); b["url"] != "https://example.com/recipe" {
		t.Fatalf("unexpected import body %v", b)
	}
}

func TestCreateFood(t *testing.T) {
	cs, m := connect(t)
	res, _ := call(t, cs, "create_food", map[string]any{"name": "spinach"})
	mustFail(t, res, `already exists as "Spinach"`)
	res, _ = call(t, cs, "create_food", map[string]any{"name": "Cherry tomato", "plural_name": "Cherry tomatoes", "aliases": []string{"cocktail tomato"}})
	mustSucceed(t, res)
	if b := body(t, m, "POST", "/api/foods"); b["pluralName"] != "Cherry tomatoes" || len(b["aliases"].([]any)) != 1 {
		t.Fatalf("unexpected food %v", b)
	}
}

func TestMealPlanWrites(t *testing.T) {
	cs, m := connect(t)
	res, _ := call(t, cs, "add_mealplan_entry", map[string]any{"date": "2026-12-15", "entry_type": "supper", "recipe": "creamy-spinach-gnocchi"})
	mustFail(t, res, "entry_type must be one of")
	res, _ = call(t, cs, "add_mealplan_entry", map[string]any{"date": "2026-12-15", "entry_type": "dinner"})
	mustFail(t, res, "either recipe or title")
	res, _ = call(t, cs, "add_mealplan_entry", map[string]any{"date": "2026-12-15", "entry_type": "dinner", "recipe": "creamy-spinach-gnocchi"})
	mustSucceed(t, res)
	if b := body(t, m, "POST", "/api/households/mealplans"); b["recipeId"] != mealietest.RecipeID || b["entryType"] != "dinner" {
		t.Fatalf("unexpected entry %v", b)
	}
	res, _ = call(t, cs, "remove_mealplan_entry", map[string]any{"id": 7})
	mustSucceed(t, res)
}

func TestShoppingWrites(t *testing.T) {
	cs, m := connect(t)
	res, _ := call(t, cs, "add_shopping_items", map[string]any{"list": "l1", "items": []any{
		map[string]any{"food": "Spinach", "quantity": 2}, map[string]any{"note": "kitchen roll"},
	}})
	mustSucceed(t, res)
	r, _ := m.Find("POST", "/api/households/shopping/items/create-bulk")
	if !strings.Contains(r.Body, `"foodId":"f1"`) || !strings.Contains(r.Body, `"note":"kitchen roll"`) {
		t.Fatalf("unexpected items %s", r.Body)
	}

	res, _ = call(t, cs, "check_shopping_items", map[string]any{"list": "l1", "items": []string{"missing"}})
	mustFail(t, res, "not on this shopping list")
	res, _ = call(t, cs, "check_shopping_items", map[string]any{"list": "l1", "items": []string{"i1"}})
	mustSucceed(t, res)
	r, _ = m.Find("PUT", "/api/households/shopping/items")
	if !strings.Contains(r.Body, `"checked":true`) || !strings.Contains(r.Body, `"id":"i1"`) {
		t.Fatalf("unexpected update %s", r.Body)
	}

	res, _ = call(t, cs, "remove_shopping_items", map[string]any{"list": "l1", "items": []string{"i1"}})
	mustSucceed(t, res)
	r, _ = m.Find("DELETE", "/api/households/shopping/items")
	if r.URL.Query().Get("ids") != "i1" {
		t.Fatalf("unexpected delete %s", r.URL)
	}

	res, _ = call(t, cs, "add_recipe_to_shopping_list", map[string]any{"list": "l1", "recipe": "creamy-spinach-gnocchi", "scale": 2})
	mustSucceed(t, res)
	r, _ = m.Find("POST", "/api/households/shopping/lists/l1/recipe")
	if !strings.Contains(r.Body, `"recipeId":"`+mealietest.RecipeID+`"`) || !strings.Contains(r.Body, `"recipeIncrementQuantity":2`) {
		t.Fatalf("unexpected body %s", r.Body)
	}
}

func TestWriteToolsAreMarked(t *testing.T) {
	cs, _ := connect(t)
	res, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range res.Tools {
		if tool.Annotations.ReadOnlyHint == tools.IsWrite(tool.Name) {
			t.Errorf("%s: readOnlyHint %v but IsWrite %v", tool.Name, tool.Annotations.ReadOnlyHint, tools.IsWrite(tool.Name))
		}
		if tools.IsWrite(tool.Name) && tool.Annotations.DestructiveHint == nil {
			t.Errorf("%s: write tool without destructiveHint", tool.Name)
		}
	}
}

func TestCreateRecipeWithoutIngredientsClearsPlaceholders(t *testing.T) {
	cs, m := connect(t)
	res, _ := call(t, cs, "create_recipe", map[string]any{"name": "Toast"})
	mustSucceed(t, res)
	put := body(t, m, "PUT", "/api/recipes/"+mealietest.RecipeID)
	if len(put["recipeIngredient"].([]any)) != 0 || len(put["recipeInstructions"].([]any)) != 0 {
		t.Fatalf("placeholders kept: %v %v", put["recipeIngredient"], put["recipeInstructions"])
	}
	if put["name"] != "Creamy spinach gnocchi" {
		t.Fatalf("name chosen by Mealie overwritten: %v", put["name"])
	}
}

func TestCreateRecipeRemovesIncompleteRecipe(t *testing.T) {
	cs, m := connect(t)
	delete(m.Responses, "PUT /api/recipes/"+mealietest.RecipeID)
	res, _ := call(t, cs, "create_recipe", map[string]any{"name": "Toast"})
	mustFail(t, res, "not found")
	if _, ok := m.Find("DELETE", "/api/recipes/creamy-spinach-gnocchi"); !ok {
		t.Fatal("incomplete recipe not removed")
	}
}

func TestUpdateIngredientsKeepsReferencesAndShowsAmounts(t *testing.T) {
	cs, m := connect(t)
	res, _ := call(t, cs, "update_recipe", map[string]any{
		"recipe": mealietest.RecipeID,
		"ingredients": []any{
			map[string]any{"quantity": 250, "unit": "gram", "food": "Gnocchi", "note": "fresh"},
			map[string]any{"quantity": 100, "unit": "g", "food": "Spinach"},
		},
		"nutrition": map[string]any{"fatContent": "20"},
	})
	mustSucceed(t, res)
	put := body(t, m, "PUT", "/api/recipes/"+mealietest.RecipeID)
	ingredients := put["recipeIngredient"].([]any)
	if ingredients[0].(map[string]any)["referenceId"] != "r1" || ingredients[1].(map[string]any)["referenceId"] != nil {
		t.Fatalf("reference IDs: %v", ingredients)
	}
	settings := put["settings"].(map[string]any)
	if settings["disableAmount"] != false || settings["public"] != true {
		t.Fatalf("settings: %v", settings)
	}
	if n := put["nutrition"].(map[string]any); n["calories"] != "750" || n["fatContent"] != "20" {
		t.Fatalf("nutrition not merged: %v", n)
	}
}

func TestUpdateRecipeRejectsEmptyName(t *testing.T) {
	cs, _ := connect(t)
	res, _ := call(t, cs, "update_recipe", map[string]any{"recipe": mealietest.RecipeID, "name": " "})
	mustFail(t, res, "name must not be empty")
}

func TestSetImageUsesSlug(t *testing.T) {
	cs, m := connect(t)
	res, _ := call(t, cs, "set_recipe_image_from_url", map[string]any{"recipe": mealietest.RecipeID, "url": "https://example.com/a.jpg"})
	mustSucceed(t, res)
	if _, ok := m.Find("POST", "/api/recipes/creamy-spinach-gnocchi/image"); !ok {
		t.Fatal("image not set by slug")
	}
}

func TestUploadLinkUsesSlug(t *testing.T) {
	cs, _ := connect(t)
	res, out := call(t, cs, "get_recipe_image_upload_link", map[string]any{"recipe": mealietest.RecipeID})
	mustSucceed(t, res)
	if !strings.Contains(out, `"url":"https://mcp.example.test/recipe-image/creamy-spinach-gnocchi?sub="`) ||
		!strings.Contains(out, `"expires_at":"2026-12-27T12:15:00Z"`) {
		t.Fatalf("output: %s", out)
	}

	res, _ = call(t, cs, "get_recipe_image_upload_link", map[string]any{"recipe": "no-such-recipe"})
	mustFail(t, res, "recipe not found")
}

func TestURLsMustBePublic(t *testing.T) {
	cs, _ := connect(t)
	for _, u := range []string{"http://localhost:9000/api", "http://127.0.0.1/", "http://10.0.0.5/x", "http://[::1]/", "http://169.254.169.254/latest", "http://mealie.local/", "http://[::ffff:192.168.1.1]/"} {
		res, _ := call(t, cs, "import_recipe_from_url", map[string]any{"url": u})
		mustFail(t, res, "public web")
	}
}

func TestShoppingItemsWithFoodAreMarked(t *testing.T) {
	cs, m := connect(t)
	res, _ := call(t, cs, "add_shopping_items", map[string]any{"list": "l1", "items": []any{map[string]any{"food": "Spinach"}, map[string]any{"note": "foil"}}})
	mustSucceed(t, res)
	r, _ := m.Find("POST", "/api/households/shopping/items/create-bulk")
	var items []map[string]any
	_ = json.Unmarshal([]byte(r.Body), &items)
	if items[0]["isFood"] != true || items[1]["isFood"] != false {
		t.Fatalf("isFood: %s", r.Body)
	}
}

func TestDuplicateNewTagsCreatedOnce(t *testing.T) {
	cs, m := connect(t)
	res, _ := call(t, cs, "update_recipe", map[string]any{"recipe": mealietest.RecipeID, "tags": []string{"Quick", "quick"}})
	mustSucceed(t, res)
	n := 0
	for _, r := range m.Requests() {
		if r.Method == "POST" && r.URL.Path == "/api/organizers/tags" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("created %d tags, want 1", n)
	}
}
