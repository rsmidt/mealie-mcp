package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rsmidt/mealie-mcp/internal/mealie"
)

var (
	writeMu    sync.RWMutex
	writeTools = map[string]bool{}
)

// IsWrite reports whether the tool changes data and therefore needs the write scope.
func IsWrite(name string) bool {
	writeMu.RLock()
	defer writeMu.RUnlock()
	return writeTools[name]
}

type effect int

const (
	additive effect = iota
	overwrite
	destructive
)

func addWrite[In, Out any](s *mcp.Server, t *mcp.Tool, e effect, openWorld bool, h mcp.ToolHandlerFor[In, Out]) {
	t.Annotations.DestructiveHint = new(e != additive)
	t.Annotations.IdempotentHint = e != additive
	t.Annotations.OpenWorldHint = new(openWorld)
	writeMu.Lock()
	writeTools[t.Name] = true
	writeMu.Unlock()
	mcp.AddTool(s, t, h)
}

// confirm asks the user to confirm through the client, if the client can ask: it returns an
// input-required result for the first call and an error if the retried call was not accepted.
// Before protocol 2026-07-28 asking needs a server-to-client request, which a stateless server
// cannot receive an answer to; those clients only have the destructive hint to go by.
func confirm(req *mcp.CallToolRequest, question string) (*mcp.CallToolResult, error) {
	if req.ProtocolVersion() < "2026-07-28" {
		return nil, nil
	}
	if caps := req.ClientCapabilities(); caps == nil || caps.Elicitation == nil {
		return nil, nil
	}
	answer, asked := req.Params.InputResponses["confirm"]
	if !asked {
		return &mcp.CallToolResult{InputRequests: mcp.InputRequestMap{"confirm": &mcp.ElicitParams{
			Message:         question,
			RequestedSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		}}}, nil
	}
	if r, ok := answer.(*mcp.ElicitResult); ok && r.Action == "accept" {
		return nil, nil
	}
	return nil, errors.New("not deleted: the user did not confirm")
}

func title(s string) *mcp.ToolAnnotations { return &mcp.ToolAnnotations{Title: s} }

type RecipeRef struct {
	Recipe string `json:"recipe" jsonschema:"recipe ID (preferred, stable) or slug"`
}

type CreateRecipeInput struct {
	Name string `json:"name"`
	RecipeFields
}

type UpdateRecipeInput struct {
	Recipe string `json:"recipe" jsonschema:"recipe ID (preferred, stable) or slug"`
	RecipeFields
}

type DeletedOutput struct {
	Deleted string `json:"deleted"`
}

type ImportInput struct {
	URL         string `json:"url" jsonschema:"web page with the recipe"`
	IncludeTags bool   `json:"include_tags,omitempty" jsonschema:"also import the page's keywords as tags"`
}

type ImageInput struct {
	Recipe string `json:"recipe" jsonschema:"recipe ID (preferred, stable) or slug"`
	URL    string `json:"url" jsonschema:"URL of the image"`
}

type UploadLinkOutput struct {
	URL       string    `json:"url" jsonschema:"link for the user to open"`
	ExpiresAt time.Time `json:"expires_at"`
	Recipe    string    `json:"recipe" jsonschema:"recipe name"`
}

type OKOutput struct {
	OK bool `json:"ok"`
}

func registerRecipeWrites(s *mcp.Server, c *mealie.Client, links Linker) {
	addWrite(s, &mcp.Tool{
		Name: "create_recipe",
		Description: "Creates a recipe. Ingredients must reference existing foods and units: look them up with " +
			"match_foods and match_units first, and create missing ones with create_food and create_unit.",
		Annotations: title("Create recipe"),
	}, additive, false, func(ctx context.Context, _ *mcp.CallToolRequest, in CreateRecipeInput) (*mcp.CallToolResult, mealie.Recipe, error) {
		if strings.TrimSpace(in.Name) == "" {
			return nil, mealie.Recipe{}, errors.New("name is required")
		}
		// Mealie fills new recipes with an example ingredient and step on some versions.
		if in.Ingredients == nil {
			in.Ingredients = []IngredientInput{}
		}
		if in.Instructions == nil {
			in.Instructions = []InstructionInput{}
		}
		// Resolved before anything is created, so unknown names leave no empty recipe behind.
		changes := mealie.Raw{}
		if err := newVocabulary(c).apply(ctx, in.RecipeFields, changes); err != nil {
			return nil, mealie.Recipe{}, err
		}
		// Mealie picks a unique name ("Pancakes (1)") if the name is taken; keep it.
		slug, err := c.CreateRecipe(ctx, in.Name)
		if err != nil {
			return nil, mealie.Recipe{}, err
		}
		r, err := updateRecipe(ctx, c, slug, changes)
		if err != nil {
			if derr := c.DeleteRecipe(ctx, slug); derr != nil {
				slog.WarnContext(ctx, "removing incomplete recipe failed", "slug", slug, "err", derr)
			}
			return nil, mealie.Recipe{}, err
		}
		return nil, r, nil
	})

	addWrite(s, &mcp.Tool{
		Name: "update_recipe",
		Description: "Changes a recipe. Only the given fields change; a given list (ingredients, instructions, " +
			"notes, categories, tags, tools) replaces the existing one completely, so send the full list. " +
			"Nutrition values are merged. Replacing the instructions removes links between steps and ingredients.",
		Annotations: title("Update recipe"),
	}, overwrite, false, func(ctx context.Context, _ *mcp.CallToolRequest, in UpdateRecipeInput) (*mcp.CallToolResult, mealie.Recipe, error) {
		if in.Name != nil && strings.TrimSpace(*in.Name) == "" {
			return nil, mealie.Recipe{}, errors.New("name must not be empty")
		}
		changes := mealie.Raw{}
		if err := newVocabulary(c).apply(ctx, in.RecipeFields, changes); err != nil {
			return nil, mealie.Recipe{}, err
		}
		r, err := updateRecipe(ctx, c, in.Recipe, changes)
		return nil, r, notFound(err, "recipe")
	})

	addWrite(s, &mcp.Tool{
		Name:        "delete_recipe",
		Description: "Deletes a recipe permanently. Recent Mealie versions only allow deleting recipes created by the Mealie user of this server.",
		Annotations: title("Delete recipe"),
	}, destructive, false, func(ctx context.Context, req *mcp.CallToolRequest, in RecipeRef) (*mcp.CallToolResult, DeletedOutput, error) {
		r, err := c.Recipe(ctx, in.Recipe)
		if err != nil {
			return nil, DeletedOutput{}, notFound(err, "recipe")
		}
		if ask, err := confirm(req, fmt.Sprintf("Delete the recipe %q permanently?", r.Name)); ask != nil || err != nil {
			return ask, DeletedOutput{}, err
		}
		if err := c.DeleteRecipe(ctx, r.ID); err != nil {
			return nil, DeletedOutput{}, err
		}
		return nil, DeletedOutput{Deleted: r.Name}, nil
	})

	addWrite(s, &mcp.Tool{
		Name:        "import_recipe_from_url",
		Description: "Lets Mealie scrape a recipe from a web page and creates it. Review the result with get_recipe.",
		Annotations: title("Import recipe from URL"),
	}, additive, true, func(ctx context.Context, _ *mcp.CallToolRequest, in ImportInput) (*mcp.CallToolResult, mealie.Recipe, error) {
		if err := webURL(in.URL); err != nil {
			return nil, mealie.Recipe{}, err
		}
		slug, err := c.ImportRecipe(ctx, in.URL, in.IncludeTags)
		if err != nil {
			return nil, mealie.Recipe{}, err
		}
		r, err := c.Recipe(ctx, slug)
		if err != nil {
			return nil, mealie.Recipe{Slug: slug}, readBackFailed(ctx, err)
		}
		return nil, r, nil
	})

	addWrite(s, &mcp.Tool{
		Name: "set_recipe_image_from_url",
		Description: "Lets Mealie download an image from the web and use it as the recipe's image. " +
			"For a photo the user has, use get_recipe_image_upload_link instead.",
		Annotations: title("Set recipe image"),
	}, overwrite, true, func(ctx context.Context, _ *mcp.CallToolRequest, in ImageInput) (*mcp.CallToolResult, OKOutput, error) {
		if err := webURL(in.URL); err != nil {
			return nil, OKOutput{}, err
		}
		// This Mealie endpoint only accepts slugs.
		r, err := c.Recipe(ctx, in.Recipe)
		if err != nil {
			return nil, OKOutput{}, notFound(err, "recipe")
		}
		err = c.SetRecipeImageFromURL(ctx, r.Slug, in.URL)
		return nil, OKOutput{OK: err == nil}, err
	})

	// A write tool: the link lets its holder replace the image, so it needs the write scope.
	addWrite(s, &mcp.Tool{
		Name: "get_recipe_image_upload_link",
		Description: "Returns a link where the user can upload a photo (JPEG, PNG or WebP, up to 10 MB) as the " +
			"recipe's image. The link is valid for 15 minutes and works once. Give it to the user; the image " +
			"changes once they upload. For an image already on the web, use set_recipe_image_from_url.",
		Annotations: title("Get recipe image upload link"),
	}, additive, false, func(ctx context.Context, req *mcp.CallToolRequest, in RecipeRef) (*mcp.CallToolResult, UploadLinkOutput, error) {
		// The upload endpoint only accepts slugs.
		r, err := c.Recipe(ctx, in.Recipe)
		if err != nil {
			return nil, UploadLinkOutput{}, notFound(err, "recipe")
		}
		var sub string
		if extra := req.GetExtra(); extra != nil && extra.TokenInfo != nil {
			sub = extra.TokenInfo.UserID
		}
		u, exp := links.Link(r.Slug, r.Name, sub)
		return nil, UploadLinkOutput{URL: u, ExpiresAt: exp, Recipe: r.Name}, nil
	})
}

// ponytail: serializes all recipe updates in this process, which is enough for one replica;
// Mealie has no conditional updates to build anything finer on.
var recipeUpdates sync.Mutex

// updateRecipe merges changes into the current recipe and returns the result. Renaming changes
// the slug, so the recipe is addressed by ID after the update.
func updateRecipe(ctx context.Context, c *mealie.Client, idOrSlug string, changes mealie.Raw) (mealie.Recipe, error) {
	recipeUpdates.Lock()
	defer recipeUpdates.Unlock()
	raw, err := c.RawRecipe(ctx, idOrSlug)
	if err != nil {
		return mealie.Recipe{}, err
	}
	id, _ := raw["id"].(string)
	mergeRecipe(raw, changes)
	if err := c.UpdateRecipe(ctx, id, raw); err != nil {
		return mealie.Recipe{}, err
	}
	r, err := c.Recipe(ctx, id)
	if err != nil {
		return mealie.Recipe{ID: id}, readBackFailed(ctx, err)
	}
	return r, nil
}

func mergeRecipe(raw, changes mealie.Raw) {
	for k, v := range changes {
		switch k {
		case "nutrition":
			raw[k] = mergeMaps(raw[k], v)
		case "recipeIngredient":
			keepReferenceIDs(raw[k], v.([]map[string]any))
			raw[k] = v
			// Amounts are hidden while disableAmount is set (Mealie before 3.1, where it is on by default).
			raw["settings"] = mergeMaps(raw["settings"], map[string]any{"disableAmount": false})
		default:
			raw[k] = v
		}
	}
}

func mergeMaps(old, changes any) map[string]any {
	out := map[string]any{}
	for _, m := range []any{old, changes} {
		b, _ := json.Marshal(m)
		_ = json.Unmarshal(b, &out)
	}
	return out
}

// keepReferenceIDs gives replaced ingredients the referenceId of an unchanged old ingredient, so
// links from steps to ingredients survive an update that does not touch them.
func keepReferenceIDs(old any, ingredients []map[string]any) {
	oldList, _ := old.([]any)
	used := make([]bool, len(oldList))
	for _, ing := range ingredients {
		for i, o := range oldList {
			om, _ := o.(map[string]any)
			if !used[i] && om != nil && sameIngredient(om, ing) {
				ing["referenceId"] = om["referenceId"]
				used[i] = true
				break
			}
		}
	}
}

func sameIngredient(a, b map[string]any) bool {
	id := func(m map[string]any, k string) any {
		if o, ok := m[k].(map[string]any); ok {
			return o["id"]
		}
		return nil
	}
	return id(a, "food") == id(b, "food") && id(a, "unit") == id(b, "unit") &&
		a["note"] == b["note"] && fmt.Sprint(a["quantity"]) == fmt.Sprint(b["quantity"])
}

// readBackFailed reports success when a change was made but reading the result failed, so the
// model does not retry and apply the change twice.
func readBackFailed(ctx context.Context, err error) error {
	slog.WarnContext(ctx, "reading the result of a successful change failed", "err", err)
	return nil
}

// webURL rejects URLs that are obviously not on the public web. Names that resolve to private
// addresses can only be stopped by Mealie (3.26+) or an egress policy on Mealie's network.
func webURL(s string) error {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" {
		return errors.New("url must be an absolute http or https URL")
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return errors.New("url must point to the public web")
	}
	if ip, err := netip.ParseAddr(host); err == nil && !isPublic(ip) {
		return errors.New("url must point to the public web")
	}
	return nil
}

func isPublic(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast()
}

type CreateFoodInput struct {
	Name        string   `json:"name" jsonschema:"singular name, in the language of the existing foods"`
	PluralName  string   `json:"plural_name,omitempty"`
	Description string   `json:"description,omitempty"`
	Aliases     []string `json:"aliases,omitempty" jsonschema:"other names that should match this food"`
}

type CreateUnitInput struct {
	Name               string   `json:"name"`
	PluralName         string   `json:"plural_name,omitempty"`
	Abbreviation       string   `json:"abbreviation,omitempty"`
	PluralAbbreviation string   `json:"plural_abbreviation,omitempty"`
	UseAbbreviation    bool     `json:"use_abbreviation,omitempty" jsonschema:"show the abbreviation instead of the name in recipes"`
	Fraction           bool     `json:"fraction,omitempty" jsonschema:"show quantities as fractions, e.g. 1/2 cup"`
	Aliases            []string `json:"aliases,omitempty"`
}

func registerVocabularyWrites(s *mcp.Server, c *mealie.Client) {
	addWrite(s, &mcp.Tool{
		Name:        "create_food",
		Description: "Adds a food (ingredient) to Mealie. Check with match_foods first that it does not exist under another name.",
		Annotations: title("Create food"),
	}, additive, false, func(ctx context.Context, _ *mcp.CallToolRequest, in CreateFoodInput) (*mcp.CallToolResult, mealie.Food, error) {
		if err := ensureNew(ctx, newVocabulary(c), "foods", foodFields, in.Name, in.PluralName); err != nil {
			return nil, mealie.Food{}, err
		}
		f, err := c.CreateFood(ctx, mealie.NewFood{Name: in.Name, PluralName: in.PluralName, Description: in.Description, Aliases: aliases(in.Aliases)})
		return nil, f, err
	})

	addWrite(s, &mcp.Tool{
		Name:        "create_unit",
		Description: "Adds a unit of measurement to Mealie. Check with match_units first that it does not exist under another name.",
		Annotations: title("Create unit"),
	}, additive, false, func(ctx context.Context, _ *mcp.CallToolRequest, in CreateUnitInput) (*mcp.CallToolResult, mealie.Unit, error) {
		if err := ensureNew(ctx, newVocabulary(c), "units", unitFields, in.Name, in.PluralName, in.Abbreviation); err != nil {
			return nil, mealie.Unit{}, err
		}
		u, err := c.CreateUnit(ctx, mealie.NewUnit{
			Name: in.Name, PluralName: in.PluralName, Abbreviation: in.Abbreviation, PluralAbbreviation: in.PluralAbbreviation,
			UseAbbreviation: in.UseAbbreviation, Fraction: in.Fraction, Aliases: aliases(in.Aliases),
		})
		return nil, u, err
	})
}

func ensureNew(ctx context.Context, v *vocabulary, kind string, fields []string, names ...string) error {
	if strings.TrimSpace(names[0]) == "" {
		return errors.New("name is required")
	}
	for _, n := range names {
		if n == "" {
			continue
		}
		existing, err := v.find(ctx, kind, n, fields...)
		if err != nil {
			return err
		}
		if existing != nil {
			return fmt.Errorf("%q already exists as %q (ID %v)", n, existing["name"], existing["id"])
		}
	}
	return nil
}

func aliases(names []string) []mealie.Alias {
	out := make([]mealie.Alias, 0, len(names))
	for _, n := range names {
		out = append(out, mealie.Alias{Name: n})
	}
	return out
}

var entryTypes = []string{"breakfast", "lunch", "dinner", "side", "snack", "drink", "dessert"}

type AddPlanEntryInput struct {
	Date      string `json:"date" jsonschema:"YYYY-MM-DD"`
	EntryType string `json:"entry_type" jsonschema:"breakfast, lunch, dinner, side, snack, drink or dessert"`
	Recipe    string `json:"recipe,omitempty" jsonschema:"recipe ID or slug; either recipe or title is required"`
	Title     string `json:"title,omitempty" jsonschema:"title of an entry without a recipe"`
	Text      string `json:"text,omitempty"`
}

type PlanEntryRef struct {
	ID int `json:"id" jsonschema:"meal plan entry ID from get_mealplan"`
}

func registerPlanWrites(s *mcp.Server, c *mealie.Client) {
	addWrite(s, &mcp.Tool{
		Name:        "add_mealplan_entry",
		Description: "Adds a recipe or a free-text entry to the household's meal plan.",
		Annotations: title("Add meal plan entry"),
	}, additive, false, func(ctx context.Context, _ *mcp.CallToolRequest, in AddPlanEntryInput) (*mcp.CallToolResult, mealie.PlanEntry, error) {
		if _, err := parseDate("date", in.Date); err != nil {
			return nil, mealie.PlanEntry{}, err
		}
		if !slices.Contains(entryTypes, in.EntryType) {
			return nil, mealie.PlanEntry{}, fmt.Errorf("entry_type must be one of %s", strings.Join(entryTypes, ", "))
		}
		e := mealie.NewPlanEntry{Date: in.Date, EntryType: in.EntryType, Title: in.Title, Text: in.Text}
		switch {
		case in.Recipe != "":
			r, err := c.Recipe(ctx, in.Recipe)
			if err != nil {
				return nil, mealie.PlanEntry{}, notFound(err, "recipe")
			}
			e.RecipeID = r.ID
		case in.Title == "":
			return nil, mealie.PlanEntry{}, errors.New("either recipe or title is required")
		}
		entry, err := c.AddPlanEntry(ctx, e)
		return nil, entry, err
	})

	addWrite(s, &mcp.Tool{
		Name:        "remove_mealplan_entry",
		Description: "Removes an entry from the meal plan. The recipe itself is not affected.",
		Annotations: title("Remove meal plan entry"),
	}, destructive, false, func(ctx context.Context, _ *mcp.CallToolRequest, in PlanEntryRef) (*mcp.CallToolResult, OKOutput, error) {
		err := c.DeletePlanEntry(ctx, in.ID)
		return nil, OKOutput{OK: err == nil}, notFound(err, "meal plan entry")
	})
}

type ShoppingItemInput struct {
	Quantity float64 `json:"quantity,omitempty" jsonschema:"amount, default 1"`
	Unit     string  `json:"unit,omitempty" jsonschema:"existing unit name, abbreviation or ID"`
	Food     string  `json:"food,omitempty" jsonschema:"existing food name or ID; omit for free-text items"`
	Note     string  `json:"note,omitempty" jsonschema:"details, or the whole item as text if food is omitted"`
}

type AddShoppingItemsInput struct {
	List  string              `json:"list" jsonschema:"shopping list ID from list_shopping_lists"`
	Items []ShoppingItemInput `json:"items"`
}

type AddRecipeToListInput struct {
	List   string  `json:"list" jsonschema:"shopping list ID from list_shopping_lists"`
	Recipe string  `json:"recipe" jsonschema:"recipe ID or slug"`
	Scale  float64 `json:"scale,omitempty" jsonschema:"multiplier for the ingredient quantities, default 1"`
}

type ShoppingItemsInput struct {
	List  string   `json:"list" jsonschema:"shopping list ID"`
	Items []string `json:"items" jsonschema:"item IDs from get_shopping_list"`
}

type CheckShoppingItemsInput struct {
	ShoppingItemsInput
	Checked *bool `json:"checked,omitempty" jsonschema:"true to check the items off (default), false to uncheck them"`
}

func registerShoppingWrites(s *mcp.Server, c *mealie.Client) {
	addWrite(s, &mcp.Tool{
		Name:        "add_shopping_items",
		Description: "Adds items to a shopping list.",
		Annotations: title("Add shopping list items"),
	}, additive, false, func(ctx context.Context, _ *mcp.CallToolRequest, in AddShoppingItemsInput) (*mcp.CallToolResult, mealie.ShoppingList, error) {
		items, err := shoppingItems(ctx, newVocabulary(c), in)
		if err != nil {
			return nil, mealie.ShoppingList{}, err
		}
		if err := c.AddShoppingItems(ctx, items); err != nil {
			return nil, mealie.ShoppingList{}, err
		}
		return nil, readShoppingList(ctx, c, in.List), nil
	})

	addWrite(s, &mcp.Tool{
		Name:        "add_recipe_to_shopping_list",
		Description: "Adds all ingredients of a recipe to a shopping list, merging them with items already on it.",
		Annotations: title("Add recipe to shopping list"),
	}, additive, false, func(ctx context.Context, _ *mcp.CallToolRequest, in AddRecipeToListInput) (*mcp.CallToolResult, mealie.ShoppingList, error) {
		r, err := c.Recipe(ctx, in.Recipe)
		if err != nil {
			return nil, mealie.ShoppingList{}, notFound(err, "recipe")
		}
		scale := in.Scale
		if scale <= 0 {
			scale = 1
		}
		if err := c.AddRecipeToShoppingList(ctx, in.List, r.ID, scale); err != nil {
			return nil, mealie.ShoppingList{}, notFound(err, "shopping list")
		}
		return nil, readShoppingList(ctx, c, in.List), nil
	})

	addWrite(s, &mcp.Tool{
		Name:        "check_shopping_items",
		Description: "Checks items on a shopping list off, or unchecks them.",
		Annotations: title("Check shopping list items"),
	}, overwrite, false, func(ctx context.Context, _ *mcp.CallToolRequest, in CheckShoppingItemsInput) (*mcp.CallToolResult, mealie.ShoppingList, error) {
		items, err := listItems(ctx, c, in.ShoppingItemsInput)
		if err != nil {
			return nil, mealie.ShoppingList{}, err
		}
		checked := in.Checked == nil || *in.Checked
		for _, it := range items {
			it["checked"] = checked
		}
		if err := c.UpdateShoppingItems(ctx, items); err != nil {
			return nil, mealie.ShoppingList{}, err
		}
		return nil, readShoppingList(ctx, c, in.List), nil
	})

	addWrite(s, &mcp.Tool{
		Name:        "remove_shopping_items",
		Description: "Removes items from a shopping list.",
		Annotations: title("Remove shopping list items"),
	}, destructive, false, func(ctx context.Context, _ *mcp.CallToolRequest, in ShoppingItemsInput) (*mcp.CallToolResult, mealie.ShoppingList, error) {
		if _, err := listItems(ctx, c, in); err != nil {
			return nil, mealie.ShoppingList{}, err
		}
		if err := c.DeleteShoppingItems(ctx, in.Items); err != nil {
			return nil, mealie.ShoppingList{}, err
		}
		return nil, readShoppingList(ctx, c, in.List), nil
	})
}

func readShoppingList(ctx context.Context, c *mealie.Client, id string) mealie.ShoppingList {
	l, err := c.ShoppingList(ctx, id)
	if err != nil {
		_ = readBackFailed(ctx, err)
		return mealie.ShoppingList{ID: id}
	}
	return l
}

func shoppingItems(ctx context.Context, v *vocabulary, in AddShoppingItemsInput) ([]mealie.NewShoppingItem, error) {
	if len(in.Items) == 0 {
		return nil, errors.New("items must not be empty")
	}
	if _, err := v.c.ShoppingList(ctx, in.List); err != nil {
		return nil, notFound(err, "shopping list")
	}
	var unknown []string
	out := make([]mealie.NewShoppingItem, len(in.Items))
	for i, it := range in.Items {
		if it.Food == "" && it.Note == "" {
			return nil, fmt.Errorf("item %d needs a food or a note", i+1)
		}
		item := mealie.NewShoppingItem{ShoppingListID: in.List, Quantity: it.Quantity, Note: it.Note}
		if item.Quantity <= 0 {
			item.Quantity = 1
		}
		for _, ref := range []struct {
			kind, value string
			fields      []string
			id          *string
		}{
			{"foods", it.Food, foodFields, &item.FoodID},
			{"units", it.Unit, unitFields, &item.UnitID},
		} {
			if ref.value == "" {
				continue
			}
			o, err := v.find(ctx, ref.kind, ref.value, ref.fields...)
			if err != nil {
				return nil, err
			}
			if o == nil {
				unknown = append(unknown, fmt.Sprintf("%s %q", strings.TrimSuffix(ref.kind, "s"), ref.value))
				continue
			}
			*ref.id, _ = o["id"].(string)
		}
		item.IsFood = item.FoodID != ""
		out[i] = item
	}
	if len(unknown) > 0 {
		return nil, fmt.Errorf("unknown %s; use match_foods/match_units, or put the item into note as text", strings.Join(unknown, ", "))
	}
	return out, nil
}

// listItems returns the raw items with the given IDs, failing if any is not on the list.
func listItems(ctx context.Context, c *mealie.Client, in ShoppingItemsInput) ([]mealie.Raw, error) {
	if len(in.Items) == 0 {
		return nil, errors.New("items must not be empty")
	}
	l, err := c.RawShoppingList(ctx, in.List)
	if err != nil {
		return nil, notFound(err, "shopping list")
	}
	all, _ := l["listItems"].([]any)
	var out []mealie.Raw
	for _, id := range in.Items {
		i := slices.IndexFunc(all, func(a any) bool { m, _ := a.(map[string]any); return m["id"] == id })
		if i < 0 {
			return nil, fmt.Errorf("item %q is not on this shopping list", id)
		}
		out = append(out, all[i].(map[string]any))
	}
	return out, nil
}
