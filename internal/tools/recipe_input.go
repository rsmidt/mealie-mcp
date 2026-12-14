package tools

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/rsmidt/mealie-mcp/internal/mealie"
)

// RecipeFields is shared by create_recipe and update_recipe. On update, omitted fields are left
// unchanged and given lists replace the existing ones.
type RecipeFields struct {
	Name         *string            `json:"name,omitempty"`
	Description  *string            `json:"description,omitempty"`
	Servings     *float64           `json:"servings,omitempty" jsonschema:"number of servings"`
	Yield        *string            `json:"yield,omitempty" jsonschema:"free-text yield, e.g. '12 cookies'"`
	TotalTime    *string            `json:"total_time,omitempty" jsonschema:"human-readable, e.g. '45 minutes'"`
	PrepTime     *string            `json:"prep_time,omitempty" jsonschema:"human-readable, e.g. '15 minutes'"`
	CookTime     *string            `json:"cook_time,omitempty" jsonschema:"human-readable, e.g. '30 minutes'"`
	SourceURL    *string            `json:"source_url,omitempty" jsonschema:"where the recipe comes from"`
	Ingredients  []IngredientInput  `json:"ingredients,omitempty"`
	Instructions []InstructionInput `json:"instructions,omitempty"`
	Notes        []mealie.Note      `json:"notes,omitempty"`
	Nutrition    *mealie.Nutrition  `json:"nutrition,omitempty" jsonschema:"per serving, values as text, e.g. '450'"`
	Categories   []string           `json:"categories,omitempty" jsonschema:"existing category names, see list_categories"`
	Tags         []string           `json:"tags,omitempty" jsonschema:"tag names; tags that do not exist yet are created"`
	Tools        []string           `json:"tools,omitempty" jsonschema:"existing kitchen tool names, see list_tools"`
}

type IngredientInput struct {
	Section  string  `json:"section,omitempty" jsonschema:"heading of an ingredient group that starts with this ingredient"`
	Quantity float64 `json:"quantity,omitempty" jsonschema:"amount; 0 or omitted for 'to taste'"`
	Unit     string  `json:"unit,omitempty" jsonschema:"existing unit name, abbreviation or ID (see match_units); omit for countable items"`
	Food     string  `json:"food,omitempty" jsonschema:"existing food name or ID (see match_foods); omit for free-text ingredients"`
	Note     string  `json:"note,omitempty" jsonschema:"preparation details, or the whole ingredient as text if food is omitted"`
}

type InstructionInput struct {
	Title string `json:"title,omitempty"`
	Text  string `json:"text"`
}

// vocabulary resolves names to Mealie's foods, units and organizers, loading each list once.
type vocabulary struct {
	c     *mealie.Client
	lists map[string][]mealie.Raw
}

func newVocabulary(c *mealie.Client) *vocabulary {
	return &vocabulary{c: c, lists: map[string][]mealie.Raw{}}
}

func (v *vocabulary) list(ctx context.Context, kind string) ([]mealie.Raw, error) {
	if l, ok := v.lists[kind]; ok {
		return l, nil
	}
	var l []mealie.Raw
	var err error
	switch kind {
	case "foods":
		l, err = v.c.AllFoods(ctx)
	case "units":
		l, err = v.c.AllUnits(ctx)
	default:
		l, err = v.c.AllOrganizers(ctx, kind)
	}
	if err != nil {
		return nil, err
	}
	v.lists[kind] = l
	return l, nil
}

// find returns the object whose ID, or any of the given name fields or aliases, equals value
// (case-insensitive).
func (v *vocabulary) find(ctx context.Context, kind, value string, fields ...string) (mealie.Raw, error) {
	l, err := v.list(ctx, kind)
	if err != nil {
		return nil, err
	}
	for _, o := range l {
		if o["id"] == value || matchesName(o, value, fields) {
			return o, nil
		}
	}
	return nil, nil
}

func matchesName(o mealie.Raw, value string, fields []string) bool {
	for _, f := range fields {
		if s, ok := o[f].(string); ok && s != "" && strings.EqualFold(s, value) {
			return true
		}
	}
	aliases, _ := o["aliases"].([]any)
	for _, a := range aliases {
		if m, ok := a.(map[string]any); ok && matchesName(m, value, []string{"name"}) {
			return true
		}
	}
	return false
}

var (
	foodFields = []string{"name", "pluralName"}
	unitFields = []string{"name", "pluralName", "abbreviation", "pluralAbbreviation"}
	nameFields = []string{"name", "slug"}
)

// apply writes fields into a raw recipe. Unknown foods, units, categories and tools are
// collected into one error, so the model can fix all of them at once.
func (v *vocabulary) apply(ctx context.Context, f RecipeFields, r mealie.Raw) error {
	setString(r, "name", f.Name)
	setString(r, "description", f.Description)
	setString(r, "recipeYield", f.Yield)
	setString(r, "totalTime", f.TotalTime)
	setString(r, "prepTime", f.PrepTime)
	setString(r, "performTime", f.CookTime)
	setString(r, "orgURL", f.SourceURL)
	if f.Servings != nil {
		r["recipeServings"] = *f.Servings
	}
	if f.Nutrition != nil {
		r["nutrition"] = f.Nutrition
	}
	if f.Notes != nil {
		r["notes"] = f.Notes
	}
	if f.Instructions != nil {
		steps := make([]map[string]any, len(f.Instructions))
		for i, s := range f.Instructions {
			steps[i] = map[string]any{"title": s.Title, "text": s.Text, "ingredientReferences": []any{}}
		}
		r["recipeInstructions"] = steps
	}

	var unknown []string
	if f.Ingredients != nil {
		ingredients, missing, err := v.ingredients(ctx, f.Ingredients)
		if err != nil {
			return err
		}
		r["recipeIngredient"] = ingredients
		unknown = append(unknown, missing...)
	}
	var newTags []string
	for _, o := range []struct {
		key, kind, what string
		values          []string
	}{
		{"recipeCategory", "categories", "category", f.Categories},
		{"tags", "tags", "tag", f.Tags},
		{"tools", "tools", "tool", f.Tools},
	} {
		if o.values == nil {
			continue
		}
		objs, missing, err := v.organizers(ctx, o.kind, o.values)
		if err != nil {
			return err
		}
		r[o.key] = objs
		if o.kind == "tags" {
			for _, m := range missing {
				if !slices.ContainsFunc(newTags, func(t string) bool { return strings.EqualFold(t, m) }) {
					newTags = append(newTags, m)
				}
			}
			continue
		}
		for _, m := range missing {
			unknown = append(unknown, fmt.Sprintf("%s %q", o.what, m))
		}
	}
	if len(unknown) > 0 {
		return fmt.Errorf("unknown %s; use match_foods/match_units or list_categories/list_tools to find existing ones, "+
			"or create_food/create_unit to add new foods and units", strings.Join(unknown, ", "))
	}
	// Only created once nothing else can fail, so a rejected call leaves no stray tags behind.
	for _, name := range newTags {
		tag, err := v.c.CreateTag(ctx, name)
		if err != nil {
			return err
		}
		v.lists["tags"] = append(v.lists["tags"], tag)
		r["tags"] = append(r["tags"].([]mealie.Raw), tag)
	}
	return nil
}

func (v *vocabulary) ingredients(ctx context.Context, in []IngredientInput) ([]map[string]any, []string, error) {
	var unknown []string
	out := make([]map[string]any, len(in))
	for i, ing := range in {
		var food, unit mealie.Raw
		var err error
		if ing.Food != "" {
			if food, err = v.find(ctx, "foods", ing.Food, foodFields...); err != nil {
				return nil, nil, err
			}
			if food == nil {
				unknown = append(unknown, fmt.Sprintf("food %q", ing.Food))
			}
		}
		if ing.Unit != "" {
			if unit, err = v.find(ctx, "units", ing.Unit, unitFields...); err != nil {
				return nil, nil, err
			}
			if unit == nil {
				unknown = append(unknown, fmt.Sprintf("unit %q", ing.Unit))
			}
		}
		out[i] = map[string]any{
			"title": ing.Section, "quantity": ing.Quantity, "note": ing.Note,
			"food": food, "unit": unit, "display": "", "originalText": nil,
		}
	}
	return out, slices.Compact(unknown), nil
}

func (v *vocabulary) organizers(ctx context.Context, kind string, names []string) ([]mealie.Raw, []string, error) {
	var missing []string
	out := make([]mealie.Raw, 0, len(names))
	for _, name := range names {
		o, err := v.find(ctx, kind, name, nameFields...)
		if err != nil {
			return nil, nil, err
		}
		if o == nil {
			missing = append(missing, name)
			continue
		}
		out = append(out, o)
	}
	return out, missing, nil
}

func setString(r mealie.Raw, key string, v *string) {
	if v != nil {
		r[key] = *v
	}
}
