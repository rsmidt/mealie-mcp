package tools

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rsmidt/mealie-mcp/internal/mealie"
)

type SearchRecipesInput struct {
	Query   string `json:"query" jsonschema:"text to search for in recipe names and descriptions"`
	PerPage int    `json:"per_page,omitempty" jsonschema:"maximum number of results, 1-50, default 20"`
}

type SearchRecipesOutput struct {
	Recipes []mealie.RecipeSummary `json:"recipes"`
	Total   int                    `json:"total"`
}

func Register(s *mcp.Server, c *mealie.Client) {
	closed := false
	mcp.AddTool(s, &mcp.Tool{
		Name:        "search_recipes",
		Title:       "Search recipes",
		Description: "Searches Mealie recipes by name and description.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closed},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in SearchRecipesInput) (*mcp.CallToolResult, SearchRecipesOutput, error) {
		perPage := in.PerPage
		if perPage <= 0 || perPage > 50 {
			perPage = 20
		}
		recipes, total, err := c.SearchRecipes(ctx, in.Query, perPage)
		if err != nil {
			return nil, SearchRecipesOutput{}, err
		}
		if recipes == nil {
			recipes = []mealie.RecipeSummary{}
		}
		return nil, SearchRecipesOutput{Recipes: recipes, Total: total}, nil
	})
}
