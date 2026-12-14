package tools

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rsmidt/mealie-mcp/internal/mealie"
)

const maxPlanDays = 62

type SearchRecipesInput struct {
	Query      string   `json:"query,omitempty" jsonschema:"text matched against recipe names, descriptions and ingredients; omit to list all recipes"`
	Categories []string `json:"categories,omitempty" jsonschema:"only recipes in all of these categories (names, slugs or IDs from list_categories)"`
	Tags       []string `json:"tags,omitempty" jsonschema:"only recipes with all of these tags (names, slugs or IDs from list_tags)"`
	Page       int      `json:"page,omitempty" jsonschema:"page number, starting at 1"`
	PerPage    int      `json:"per_page,omitempty" jsonschema:"results per page, 1-50, default 20"`
}

type SearchRecipesOutput struct {
	Recipes    []mealie.RecipeSummary `json:"recipes"`
	Page       int                    `json:"page"`
	TotalPages int                    `json:"total_pages"`
	Total      int                    `json:"total"`
}

type GetRecipeInput struct {
	Recipe string `json:"recipe" jsonschema:"recipe ID (preferred, stable) or slug"`
}

type MatchInput struct {
	Query string `json:"query" jsonschema:"name to look for, singular or plural"`
	Limit int    `json:"limit,omitempty" jsonschema:"maximum matches, 1-50, default 10"`
}

type FoodsOutput struct {
	Foods []mealie.Food `json:"foods"`
}

type UnitsOutput struct {
	Units []mealie.Unit `json:"units"`
}

type OrganizersOutput struct {
	Items []mealie.Organizer `json:"items"`
}

type MealPlanInput struct {
	StartDate string `json:"start_date" jsonschema:"first day, YYYY-MM-DD"`
	EndDate   string `json:"end_date" jsonschema:"last day (inclusive), YYYY-MM-DD, at most 62 days after start_date"`
}

type MealPlanOutput struct {
	Entries []mealie.PlanEntry `json:"entries"`
}

type ShoppingListsOutput struct {
	Lists []mealie.ShoppingList `json:"lists"`
}

type GetShoppingListInput struct {
	ID string `json:"id" jsonschema:"shopping list ID from list_shopping_lists"`
}

type empty struct{}

func registerRead(s *mcp.Server, c *mealie.Client) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "search_recipes",
		Description: "Searches the recipes in Mealie. Returns summaries; use get_recipe for ingredients and instructions.",
		Annotations: readOnly("Search recipes"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in SearchRecipesInput) (*mcp.CallToolResult, SearchRecipesOutput, error) {
		categories, err := resolveOrganizers(ctx, c, "categories", "category", in.Categories)
		if err != nil {
			return nil, SearchRecipesOutput{}, err
		}
		tags, err := resolveOrganizers(ctx, c, "tags", "tag", in.Tags)
		if err != nil {
			return nil, SearchRecipesOutput{}, err
		}
		p, err := c.SearchRecipes(ctx, mealie.RecipeQuery{
			Search: in.Query, Categories: categories, Tags: tags,
			Page: clamp(in.Page, 1, 1<<20), PerPage: clamp(in.PerPage, 20, 50),
		})
		return nil, SearchRecipesOutput{Recipes: nonNil(p.Items), Page: p.Page, TotalPages: p.TotalPages, Total: p.Total}, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_recipe",
		Description: "Returns a recipe with its ingredients, instructions, notes and nutrition.",
		Annotations: readOnly("Get recipe"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in GetRecipeInput) (*mcp.CallToolResult, mealie.Recipe, error) {
		r, err := c.Recipe(ctx, in.Recipe)
		return nil, r, notFound(err, "recipe")
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "match_foods",
		Description: "Finds existing foods (ingredients) by name or alias. Use it to link recipe ingredients to existing foods instead of creating duplicates.",
		Annotations: readOnly("Match foods"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in MatchInput) (*mcp.CallToolResult, FoodsOutput, error) {
		foods, err := c.Foods(ctx, in.Query, clamp(in.Limit, 10, 50))
		return nil, FoodsOutput{Foods: nonNil(foods)}, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "match_units",
		Description: "Finds existing units of measurement by name, abbreviation or alias.",
		Annotations: readOnly("Match units"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in MatchInput) (*mcp.CallToolResult, UnitsOutput, error) {
		units, err := c.Units(ctx, in.Query, clamp(in.Limit, 10, 50))
		return nil, UnitsOutput{Units: nonNil(units)}, err
	})

	registerOrganizers(s, c)
	registerHousehold(s, c)
}

func registerOrganizers(s *mcp.Server, c *mealie.Client) {
	for _, o := range []struct{ name, kind, title string }{
		{"list_categories", "categories", "List categories"},
		{"list_tags", "tags", "List tags"},
		{"list_tools", "tools", "List kitchen tools"},
	} {
		mcp.AddTool(s, &mcp.Tool{
			Name:        o.name,
			Description: "Lists all recipe " + o.kind + " in Mealie.",
			Annotations: readOnly(o.title),
		}, func(ctx context.Context, _ *mcp.CallToolRequest, _ empty) (*mcp.CallToolResult, OrganizersOutput, error) {
			items, err := c.Organizers(ctx, o.kind)
			return nil, OrganizersOutput{Items: nonNil(items)}, err
		})
	}
}

func registerHousehold(s *mcp.Server, c *mealie.Client) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_mealplan",
		Description: "Returns the household's meal plan entries for a date range.",
		Annotations: readOnly("Get meal plan"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in MealPlanInput) (*mcp.CallToolResult, MealPlanOutput, error) {
		start, err := parseDate("start_date", in.StartDate)
		if err != nil {
			return nil, MealPlanOutput{}, err
		}
		end, err := parseDate("end_date", in.EndDate)
		if err != nil {
			return nil, MealPlanOutput{}, err
		}
		if end.Before(start) || end.Sub(start).Hours() > maxPlanDays*24 {
			return nil, MealPlanOutput{}, errors.New("end_date must be on or after start_date and at most 62 days later")
		}
		entries, err := c.MealPlan(ctx, in.StartDate, in.EndDate)
		return nil, MealPlanOutput{Entries: nonNil(entries)}, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_shopping_lists",
		Description: "Lists the household's shopping lists without their items.",
		Annotations: readOnly("List shopping lists"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ empty) (*mcp.CallToolResult, ShoppingListsOutput, error) {
		lists, err := c.ShoppingLists(ctx)
		return nil, ShoppingListsOutput{Lists: nonNil(lists)}, err
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_shopping_list",
		Description: "Returns a shopping list with all its items.",
		Annotations: readOnly("Get shopping list"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in GetShoppingListInput) (*mcp.CallToolResult, mealie.ShoppingList, error) {
		l, err := c.ShoppingList(ctx, in.ID)
		return nil, l, notFound(err, "shopping list")
	})
}

// resolveOrganizers maps names, slugs or IDs to slugs. Mealie silently drops filter values it
// does not know, which would turn a filtered search into a list of all recipes.
func resolveOrganizers(ctx context.Context, c *mealie.Client, kind, singular string, values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, nil
	}
	all, err := c.Organizers(ctx, kind)
	if err != nil {
		return nil, err
	}
	slugs := make([]string, 0, len(values))
	for _, v := range values {
		i := slices.IndexFunc(all, func(o mealie.Organizer) bool {
			return o.ID == v || o.Slug == v || strings.EqualFold(o.Name, v)
		})
		if i < 0 {
			return nil, fmt.Errorf("unknown %s %q, see list_%s", singular, v, kind)
		}
		slugs = append(slugs, all[i].Slug)
	}
	return slugs, nil
}

// nonNil keeps empty results as [] rather than null, which the output schema would reject.
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
