// Package tools defines the MCP tools and prompts exposed by the server.
package tools

import (
	"errors"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rsmidt/mealie-mcp/internal/mealie"
)

var notOpenWorld = new(bool)

func readOnly(title string) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{Title: title, ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: notOpenWorld}
}

// Linker creates image upload links; *upload.Signer implements it.
type Linker interface {
	Link(slug, name, sub string) (url string, expires time.Time)
}

// Register adds all tools and prompts to s.
func Register(s *mcp.Server, c *mealie.Client, links Linker) {
	registerRead(s, c)
	registerRecipeWrites(s, c, links)
	registerVocabularyWrites(s, c)
	registerPlanWrites(s, c)
	registerShoppingWrites(s, c)
	registerPrompts(s)
}

func clamp(v, def, maxV int) int {
	if v <= 0 {
		return def
	}
	return min(v, maxV)
}

func parseDate(name, s string) (time.Time, error) {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return t, fmt.Errorf("%s must be a date in YYYY-MM-DD format", name)
	}
	return t, nil
}

func notFound(err error, what string) error {
	if errors.Is(err, mealie.ErrNotFound) {
		return fmt.Errorf("%s not found", what)
	}
	return err
}
