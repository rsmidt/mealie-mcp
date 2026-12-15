package tools_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func prompt(t *testing.T, cs *mcp.ClientSession, name string, args map[string]string) (string, error) {
	t.Helper()
	res, err := cs.GetPrompt(context.Background(), &mcp.GetPromptParams{Name: name, Arguments: args})
	if err != nil {
		return "", err
	}
	return res.Messages[0].Content.(*mcp.TextContent).Text, nil
}

func TestPrompts(t *testing.T) {
	cs, _ := connect(t)
	res, err := cs.ListPrompts(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range res.Prompts {
		names = append(names, p.Name)
	}
	if strings.Join(names, ",") != "add_recipe,plan_week" {
		t.Fatalf("prompts %v", names)
	}

	text, err := prompt(t, cs, "add_recipe", map[string]string{"source": "https://example.com/gnocchi"})
	if err != nil || !strings.Contains(text, "https://example.com/gnocchi") || !strings.Contains(text, "match_foods") {
		t.Fatalf("add_recipe: %v %q", err, text)
	}

	text, err = prompt(t, cs, "plan_week", map[string]string{"start": "2026-12-21", "preferences": "vegetarian"})
	if err != nil || !strings.Contains(text, "2026-12-21 to 2026-12-27") || !strings.Contains(text, "vegetarian") {
		t.Fatalf("plan_week: %v %q", err, text)
	}
}

func TestPlanWeekStartsNextMonday(t *testing.T) {
	cs, _ := connect(t)
	text, err := prompt(t, cs, "plan_week", nil)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	for start = start.AddDate(0, 0, 1); start.Weekday() != time.Monday; start = start.AddDate(0, 0, 1) {
	}
	if !strings.Contains(text, start.Format(time.DateOnly)+" to ") {
		t.Fatalf("want start %s: %q", start.Format(time.DateOnly), text)
	}
}

func TestPromptArgumentErrors(t *testing.T) {
	cs, _ := connect(t)
	if _, err := prompt(t, cs, "plan_week", map[string]string{"start": "21.12.2026"}); err == nil || !strings.Contains(err.Error(), "YYYY-MM-DD") {
		t.Fatalf("bad date: %v", err)
	}
	if _, err := prompt(t, cs, "add_recipe", nil); err == nil {
		t.Fatal("missing source accepted")
	}
}
