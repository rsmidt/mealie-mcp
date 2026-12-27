package mealie

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/url"
	"strconv"
)

// Raw is a Mealie object as returned by the API. Updates send the whole object back, so fields
// this client does not know about survive a round trip.
type Raw = map[string]any

// RawRecipe fetches a recipe as raw JSON for a later UpdateRecipe.
func (c *Client) RawRecipe(ctx context.Context, idOrSlug string) (Raw, error) {
	var r Raw
	if err := validID("recipe id", idOrSlug); err != nil {
		return nil, err
	}
	return r, c.get(ctx, "/api/recipes/"+idOrSlug, nil, &r)
}

// CreateRecipe creates an empty recipe and returns its slug.
func (c *Client) CreateRecipe(ctx context.Context, name string) (string, error) {
	var slug string
	return slug, c.do(ctx, "POST", "/api/recipes", nil, map[string]string{"name": name}, &slug)
}

// UpdateRecipe replaces a recipe. Mealie regenerates the slug when the name changes.
func (c *Client) UpdateRecipe(ctx context.Context, id string, r Raw) error {
	if err := validID("recipe id", id); err != nil {
		return err
	}
	return c.do(ctx, "PUT", "/api/recipes/"+id, nil, r, nil)
}

func (c *Client) DeleteRecipe(ctx context.Context, id string) error {
	if err := validID("recipe id", id); err != nil {
		return err
	}
	return c.do(ctx, "DELETE", "/api/recipes/"+id, nil, nil, nil)
}

// ImportRecipe lets Mealie scrape a recipe from a web page and returns the new recipe's slug.
func (c *Client) ImportRecipe(ctx context.Context, pageURL string, includeTags bool) (string, error) {
	var slug string
	body := map[string]any{"url": pageURL, "includeTags": includeTags, "includeCategories": false}
	return slug, c.do(ctx, "POST", "/api/recipes/create/url", nil, body, &slug)
}

// SetRecipeImageFromURL lets Mealie download the image at imageURL.
func (c *Client) SetRecipeImageFromURL(ctx context.Context, idOrSlug, imageURL string) error {
	if err := validID("recipe id", idOrSlug); err != nil {
		return err
	}
	return c.do(ctx, "POST", "/api/recipes/"+idOrSlug+"/image", nil, map[string]any{"url": imageURL, "includeTags": false}, nil)
}

// UploadRecipeImage replaces a recipe's image with img, whose file extension (jpg, png, webp) is ext.
// Mealie only accepts slugs here.
func (c *Client) UploadRecipeImage(ctx context.Context, slug, ext string, img []byte) error {
	if err := validID("recipe slug", slug); err != nil {
		return err
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	f, err := w.CreateFormFile("image", "image."+ext)
	if err != nil {
		return err
	}
	if _, err := f.Write(img); err != nil {
		return err
	}
	if err := w.WriteField("extension", ext); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.send(ctx, "PUT", "/api/recipes/"+slug+"/image", nil, w.FormDataContentType(), &buf, nil)
}

// AllFoods and AllUnits return raw objects, which is what recipe ingredients embed.
func (c *Client) AllFoods(ctx context.Context) ([]Raw, error) {
	var p Page[Raw]
	err := c.get(ctx, "/api/foods", url.Values{"perPage": {"-1"}}, &p)
	return p.Items, err
}

func (c *Client) AllUnits(ctx context.Context) ([]Raw, error) {
	var p Page[Raw]
	err := c.get(ctx, "/api/units", url.Values{"perPage": {"-1"}}, &p)
	return p.Items, err
}

// AllOrganizers returns all categories, tags or tools as raw objects.
func (c *Client) AllOrganizers(ctx context.Context, kind string) ([]Raw, error) {
	var p Page[Raw]
	err := c.get(ctx, "/api/organizers/"+kind, url.Values{"perPage": {"-1"}}, &p)
	return p.Items, err
}

func (c *Client) CreateTag(ctx context.Context, name string) (Raw, error) {
	var t Raw
	return t, c.do(ctx, "POST", "/api/organizers/tags", nil, map[string]string{"name": name}, &t)
}

type NewFood struct {
	Name        string  `json:"name"`
	PluralName  string  `json:"pluralName,omitempty"`
	Description string  `json:"description"`
	Aliases     []Alias `json:"aliases"`
}

func (c *Client) CreateFood(ctx context.Context, f NewFood) (Food, error) {
	var out Food
	return out, c.do(ctx, "POST", "/api/foods", nil, f, &out)
}

type NewUnit struct {
	Name               string  `json:"name"`
	PluralName         string  `json:"pluralName,omitempty"`
	Abbreviation       string  `json:"abbreviation"`
	PluralAbbreviation string  `json:"pluralAbbreviation,omitempty"`
	UseAbbreviation    bool    `json:"useAbbreviation"`
	Fraction           bool    `json:"fraction"`
	Description        string  `json:"description"`
	Aliases            []Alias `json:"aliases"`
}

func (c *Client) CreateUnit(ctx context.Context, u NewUnit) (Unit, error) {
	var out Unit
	return out, c.do(ctx, "POST", "/api/units", nil, u, &out)
}

type NewPlanEntry struct {
	Date      string `json:"date"`
	EntryType string `json:"entryType"`
	Title     string `json:"title"`
	Text      string `json:"text"`
	RecipeID  string `json:"recipeId,omitempty"`
}

func (c *Client) AddPlanEntry(ctx context.Context, e NewPlanEntry) (PlanEntry, error) {
	var out PlanEntry
	return out, c.do(ctx, "POST", "/api/households/mealplans", nil, e, &out)
}

func (c *Client) DeletePlanEntry(ctx context.Context, id int) error {
	return c.do(ctx, "DELETE", "/api/households/mealplans/"+strconv.Itoa(id), nil, nil, nil)
}

type NewShoppingItem struct {
	ShoppingListID string `json:"shoppingListId"`
	// IsFood makes Mealie before 3.1.1 show the food and amount; later versions ignore it.
	IsFood   bool    `json:"isFood"`
	Quantity float64 `json:"quantity"`
	FoodID   string  `json:"foodId,omitempty"`
	UnitID   string  `json:"unitId,omitempty"`
	Note     string  `json:"note"`
}

func (c *Client) AddShoppingItems(ctx context.Context, items []NewShoppingItem) error {
	return c.do(ctx, "POST", "/api/households/shopping/items/create-bulk", nil, items, nil)
}

// RawShoppingList fetches a list with its items as raw JSON, for UpdateShoppingItems.
func (c *Client) RawShoppingList(ctx context.Context, id string) (Raw, error) {
	var l Raw
	if err := validID("shopping list id", id); err != nil {
		return nil, err
	}
	return l, c.get(ctx, "/api/households/shopping/lists/"+id, nil, &l)
}

func (c *Client) UpdateShoppingItems(ctx context.Context, items []Raw) error {
	return c.do(ctx, "PUT", "/api/households/shopping/items", nil, items, nil)
}

func (c *Client) DeleteShoppingItems(ctx context.Context, ids []string) error {
	for _, id := range ids {
		if err := validID("shopping item id", id); err != nil {
			return err
		}
	}
	return c.do(ctx, "DELETE", "/api/households/shopping/items", url.Values{"ids": ids}, nil, nil)
}

// AddRecipeToShoppingList adds a recipe's ingredients, multiplied by scale.
func (c *Client) AddRecipeToShoppingList(ctx context.Context, listID, recipeID string, scale float64) error {
	if err := validID("shopping list id", listID); err != nil {
		return err
	}
	body := []map[string]any{{"recipeId": recipeID, "recipeIncrementQuantity": scale}}
	return c.do(ctx, "POST", "/api/households/shopping/lists/"+listID+"/recipe", nil, body, nil)
}
