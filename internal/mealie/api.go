package mealie

import (
	"context"
	"net/url"
	"strconv"
)

type RecipeQuery struct {
	Search     string
	Categories []string
	Tags       []string
	Page       int
	PerPage    int
}

func (c *Client) SearchRecipes(ctx context.Context, q RecipeQuery) (Page[RecipeSummary], error) {
	v := url.Values{
		"search":         {q.Search},
		"page":           {strconv.Itoa(q.Page)},
		"perPage":        {strconv.Itoa(q.PerPage)},
		"orderBy":        {"name"},
		"orderDirection": {"asc"},
	}
	if q.Search == "" {
		v.Del("search")
	}
	for _, c := range q.Categories {
		v.Add("categories", c)
	}
	for _, t := range q.Tags {
		v.Add("tags", t)
	}
	// Mealie matches any of the given values by default.
	if len(q.Categories) > 0 {
		v.Set("requireAllCategories", "true")
	}
	if len(q.Tags) > 0 {
		v.Set("requireAllTags", "true")
	}
	var p Page[RecipeSummary]
	return p, c.get(ctx, "/api/recipes", v, &p)
}

// Recipe looks a recipe up by ID or slug. Slugs change when a recipe is renamed; IDs do not.
func (c *Client) Recipe(ctx context.Context, idOrSlug string) (Recipe, error) {
	var r Recipe
	if err := validID("recipe id", idOrSlug); err != nil {
		return r, err
	}
	return r, c.get(ctx, "/api/recipes/"+idOrSlug, nil, &r)
}

func (c *Client) Foods(ctx context.Context, search string, limit int) ([]Food, error) {
	var p Page[Food]
	err := c.get(ctx, "/api/foods", searchQuery(search, limit), &p)
	return p.Items, err
}

func (c *Client) Units(ctx context.Context, search string, limit int) ([]Unit, error) {
	var p Page[Unit]
	err := c.get(ctx, "/api/units", searchQuery(search, limit), &p)
	return p.Items, err
}

// Organizers lists all categories, tags or tools.
func (c *Client) Organizers(ctx context.Context, kind string) ([]Organizer, error) {
	var p Page[Organizer]
	err := c.get(ctx, "/api/organizers/"+kind, url.Values{"perPage": {"-1"}, "orderBy": {"name"}}, &p)
	return p.Items, err
}

// MealPlan returns the household's meal plan entries between start and end (YYYY-MM-DD, inclusive).
func (c *Client) MealPlan(ctx context.Context, start, end string) ([]PlanEntry, error) {
	var p Page[PlanEntry]
	q := url.Values{
		"start_date": {start}, "end_date": {end}, "perPage": {"-1"},
		"orderBy": {"date"}, "orderDirection": {"asc"},
		// Multi-day entries (Mealie 3.30+) are left out unless asked for; older versions ignore it.
		"include_week_entries": {"true"},
	}
	err := c.get(ctx, "/api/households/mealplans", q, &p)
	return p.Items, err
}

func (c *Client) ShoppingLists(ctx context.Context) ([]ShoppingList, error) {
	var p Page[ShoppingList]
	err := c.get(ctx, "/api/households/shopping/lists", url.Values{"perPage": {"-1"}}, &p)
	return p.Items, err
}

func (c *Client) ShoppingList(ctx context.Context, id string) (ShoppingList, error) {
	var l ShoppingList
	if err := validID("shopping list id", id); err != nil {
		return l, err
	}
	return l, c.get(ctx, "/api/households/shopping/lists/"+id, nil, &l)
}

func (c *Client) AppInfo(ctx context.Context) (AppInfo, error) {
	var a AppInfo
	return a, c.get(ctx, "/api/app/about", nil, &a)
}

func (c *Client) Self(ctx context.Context) (User, error) {
	var u User
	return u, c.get(ctx, "/api/users/self", nil, &u)
}

func searchQuery(search string, limit int) url.Values {
	return url.Values{"search": {search}, "perPage": {strconv.Itoa(limit)}, "page": {"1"}}
}
