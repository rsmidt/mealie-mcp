package mealie

// Only the fields the tools expose are declared; Mealie adds fields between versions and
// encoding/json ignores the ones not listed here.

type Page[T any] struct {
	Items      []T `json:"items"`
	Page       int `json:"page"`
	PerPage    int `json:"per_page"`
	Total      int `json:"total"`
	TotalPages int `json:"total_pages"`
}

type Ref struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Organizer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type Alias struct {
	Name string `json:"name"`
}

type Food struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	PluralName  string  `json:"pluralName,omitempty"`
	Description string  `json:"description,omitempty"`
	Aliases     []Alias `json:"aliases,omitempty"`
}

type Unit struct {
	ID                 string  `json:"id"`
	Name               string  `json:"name"`
	PluralName         string  `json:"pluralName,omitempty"`
	Abbreviation       string  `json:"abbreviation,omitempty"`
	PluralAbbreviation string  `json:"pluralAbbreviation,omitempty"`
	Aliases            []Alias `json:"aliases,omitempty"`
}

type Ingredient struct {
	Title       string  `json:"title,omitempty" jsonschema:"section heading that starts a new ingredient group"`
	Quantity    float64 `json:"quantity,omitempty"`
	Unit        *Ref    `json:"unit,omitempty"`
	Food        *Ref    `json:"food,omitempty"`
	Note        string  `json:"note,omitempty"`
	Display     string  `json:"display,omitempty"`
	ReferenceID string  `json:"referenceId,omitempty"`
}

type IngredientReference struct {
	ReferenceID string `json:"referenceId"`
}

type Step struct {
	ID                   string                `json:"id,omitempty"`
	Title                string                `json:"title,omitempty"`
	Text                 string                `json:"text"`
	IngredientReferences []IngredientReference `json:"ingredientReferences,omitempty"`
}

type Note struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

type Nutrition struct {
	Calories              string `json:"calories,omitempty"`
	ProteinContent        string `json:"proteinContent,omitempty"`
	FatContent            string `json:"fatContent,omitempty"`
	SaturatedFatContent   string `json:"saturatedFatContent,omitempty"`
	CarbohydrateContent   string `json:"carbohydrateContent,omitempty"`
	SugarContent          string `json:"sugarContent,omitempty"`
	FiberContent          string `json:"fiberContent,omitempty"`
	SodiumContent         string `json:"sodiumContent,omitempty"`
	CholesterolContent    string `json:"cholesterolContent,omitempty"`
	TransFatContent       string `json:"transFatContent,omitempty"`
	UnsaturatedFatContent string `json:"unsaturatedFatContent,omitempty"`
}

type RecipeSummary struct {
	ID          string      `json:"id"`
	Slug        string      `json:"slug"`
	Name        string      `json:"name"`
	Description string      `json:"description,omitempty"`
	TotalTime   string      `json:"totalTime,omitempty"`
	Rating      float64     `json:"rating,omitempty"`
	Categories  []Organizer `json:"recipeCategory,omitempty"`
	Tags        []Organizer `json:"tags,omitempty"`
	DateUpdated string      `json:"dateUpdated,omitempty"`
}

type Recipe struct {
	ID                  string       `json:"id"`
	Slug                string       `json:"slug"`
	Name                string       `json:"name"`
	Description         string       `json:"description,omitempty"`
	RecipeServings      float64      `json:"recipeServings,omitempty"`
	RecipeYieldQuantity float64      `json:"recipeYieldQuantity,omitempty"`
	RecipeYield         string       `json:"recipeYield,omitempty"`
	TotalTime           string       `json:"totalTime,omitempty"`
	PrepTime            string       `json:"prepTime,omitempty"`
	PerformTime         string       `json:"performTime,omitempty"`
	OrgURL              string       `json:"orgURL,omitempty"`
	Rating              float64      `json:"rating,omitempty"`
	Categories          []Organizer  `json:"recipeCategory,omitempty"`
	Tags                []Organizer  `json:"tags,omitempty"`
	Tools               []Organizer  `json:"tools,omitempty"`
	Ingredients         []Ingredient `json:"recipeIngredient,omitempty"`
	Instructions        []Step       `json:"recipeInstructions,omitempty"`
	Notes               []Note       `json:"notes,omitempty"`
	Nutrition           *Nutrition   `json:"nutrition,omitempty"`
	DateAdded           string       `json:"dateAdded,omitempty"`
	DateUpdated         string       `json:"dateUpdated,omitempty"`
}

type PlanEntry struct {
	ID        int            `json:"id"`
	Date      string         `json:"date"`
	EndDate   string         `json:"endDate,omitempty"`
	EntryType string         `json:"entryType"`
	Title     string         `json:"title,omitempty"`
	Text      string         `json:"text,omitempty"`
	Recipe    *RecipeSummary `json:"recipe,omitempty"`
}

type ShoppingListItem struct {
	ID       string  `json:"id"`
	Display  string  `json:"display,omitempty"`
	Quantity float64 `json:"quantity,omitempty"`
	Unit     *Ref    `json:"unit,omitempty"`
	Food     *Ref    `json:"food,omitempty"`
	Note     string  `json:"note,omitempty"`
	Checked  bool    `json:"checked"`
	Label    *Ref    `json:"label,omitempty"`
}

type ShoppingList struct {
	ID    string             `json:"id"`
	Name  string             `json:"name"`
	Items []ShoppingListItem `json:"listItems,omitempty"`
}

type AppInfo struct {
	Version string `json:"version"`
}

type User struct {
	Username    string `json:"username"`
	Admin       bool   `json:"admin"`
	CanOrganize bool   `json:"canOrganize"`
	Household   string `json:"household"`
}
