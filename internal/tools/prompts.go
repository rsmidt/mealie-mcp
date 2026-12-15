package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerPrompts(s *mcp.Server) {
	s.AddPrompt(&mcp.Prompt{
		Name:        "add_recipe",
		Title:       "Add a recipe",
		Description: "Adds a recipe from a web page or text, in the style of the recipes already in Mealie.",
		Arguments: []*mcp.PromptArgument{
			{Name: "source", Title: "Source", Description: "URL of the recipe, or the recipe as text", Required: true},
		},
	}, func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		source := strings.TrimSpace(req.Params.Arguments["source"])
		if source == "" {
			return nil, errors.New("source is required")
		}
		return userPrompt("Add this recipe to Mealie:\n\n" + source + `

Make it look like the recipes that are already there:
1. Read two or three existing recipes (search_recipes, get_recipe) and follow their language, naming, and the way they write ingredients, instructions, notes and nutrition.
2. For a web page, import it with import_recipe_from_url, read the result with get_recipe and bring it in line with update_recipe. Otherwise create it with create_recipe.
3. Link every ingredient to a food and a unit found with match_foods and match_units. Create a food or unit only if nothing matches, also not under an alias, and tell me which ones you created.
4. Assign categories from list_categories and tags from list_tags; only add a new tag if none fits.
5. Finish with a short summary of the stored recipe.`), nil
	})

	s.AddPrompt(&mcp.Prompt{
		Name:        "plan_week",
		Title:       "Plan a week",
		Description: "Proposes meals for a week from the recipes in Mealie and adds them to the meal plan once approved.",
		Arguments: []*mcp.PromptArgument{
			{Name: "start", Title: "First day", Description: "YYYY-MM-DD, default next Monday"},
			{Name: "preferences", Title: "Preferences", Description: "for example: vegetarian, quick on weekdays, lunch and dinner"},
		},
	}, func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		start := nextMonday(time.Now())
		if s := req.Params.Arguments["start"]; s != "" {
			var err error
			if start, err = parseDate("start", s); err != nil {
				return nil, err
			}
		}
		end := start.AddDate(0, 0, 6)
		text := fmt.Sprintf("Plan the meals from %s to %s with recipes from Mealie.", start.Format(time.DateOnly), end.Format(time.DateOnly))
		if p := strings.TrimSpace(req.Params.Arguments["preferences"]); p != "" {
			text += "\n\nMy preferences: " + p
		}
		return userPrompt(text + `

1. Check get_mealplan for these days and keep what is already planned. Look at the two weeks before as well, so recipes do not repeat too soon.
2. Find recipes with search_recipes. Plan dinners only, unless my preferences say otherwise, and keep the week varied.
3. Show the plan as a table of day, meal and recipe, and wait for my approval before changing anything.
4. Once approved, add the entries with add_mealplan_entry, then ask whether the ingredients should go on a shopping list (add_recipe_to_shopping_list).`), nil
	})
}

func userPrompt(text string) *mcp.GetPromptResult {
	return &mcp.GetPromptResult{Messages: []*mcp.PromptMessage{{Role: "user", Content: &mcp.TextContent{Text: text}}}}
}

// nextMonday returns the Monday after t, a week later if t is a Monday.
func nextMonday(t time.Time) time.Time {
	days := (8 - int(t.Weekday())) % 7
	if days == 0 {
		days = 7
	}
	y, m, d := t.AddDate(0, 0, days).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
