package mealietest

const RecipeID = "51e9e463-d52f-43e0-9133-be4ba064442a"

// Fixtures returns responses shaped like Mealie 3.x, including fields and nulls the client ignores.
func Fixtures() map[string]string {
	return map[string]string{
		"GET /api/app/about": `{"production":true,"version":"v3.33.0","demoStatus":false,"allowSignup":false,"enableOidc":true}`,
		"GET /api/users/self": `{"id":"8ca7a6c8-63d6-454a-b17c-a12cce5a6544","username":"mealie-mcp","fullName":"Mealie MCP",
			"email":"mcp@example.test","authMethod":"Mealie","admin":false,"group":"Home","household":"Family",
			"canInvite":false,"canManage":false,"canOrganize":true,"tokens":null}`,
		"GET /api/recipes": `{"page":1,"per_page":20,"total":1,"total_pages":1,"items":[` + recipeSummary + `],
			"next":null,"previous":null}`,
		"GET /api/recipes/" + RecipeID:            recipe,
		"GET /api/recipes/creamy-spinach-gnocchi": recipe,
		"GET /api/foods": `{"page":1,"per_page":10,"total":3,"total_pages":1,"items":[{"id":"f1","name":"Spinach",
			"pluralName":null,"description":"","extras":{},"labelId":null,"aliases":[{"name":"baby spinach"}],"label":null},
			{"id":"f2","name":"Gnocchi","pluralName":null,"aliases":[]},{"id":"f3","name":"Salt","aliases":[]}]}`,
		"GET /api/units": `{"page":1,"per_page":10,"total":1,"total_pages":1,"items":[{"id":"u1","name":"gram",
			"pluralName":"grams","description":"","fraction":false,"abbreviation":"g","useAbbreviation":true,"aliases":[]}]}`,
		"GET /api/organizers/categories": `{"page":1,"per_page":-1,"total":1,"total_pages":1,"items":[{"id":"c1","groupId":"g",
			"name":"Main course","slug":"main-course"}]}`,
		"GET /api/organizers/tags": `{"page":1,"per_page":-1,"total":0,"total_pages":0,"items":[]}`,

		"POST /api/recipes":                               `"creamy-spinach-gnocchi"`,
		"PUT /api/recipes/" + RecipeID:                    recipe,
		"DELETE /api/recipes/" + RecipeID:                 recipe,
		"POST /api/recipes/create/url":                    `"creamy-spinach-gnocchi"`,
		"POST /api/recipes/creamy-spinach-gnocchi/image":  `{"image":"abcd"}`,
		"PUT /api/recipes/creamy-spinach-gnocchi/image":   `{"image":"abce"}`,
		"POST /api/organizers/tags":                       `{"id":"tag1","groupId":"g","name":"Quick","slug":"quick"}`,
		"POST /api/foods":                                 `{"id":"f9","name":"Cherry tomato","pluralName":"Cherry tomatoes","aliases":[]}`,
		"POST /api/units":                                 `{"id":"u9","name":"pinch","abbreviation":"","aliases":[]}`,
		"POST /api/households/mealplans":                  `{"id":8,"date":"2026-12-15","entryType":"dinner","title":"","text":"","recipeId":"` + RecipeID + `"}`,
		"DELETE /api/households/mealplans/7":              `{"id":7}`,
		"POST /api/households/shopping/items/create-bulk": `{"createdItems":[],"updatedItems":[],"deletedItems":[]}`,
		"PUT /api/households/shopping/items":              `{"createdItems":[],"updatedItems":[],"deletedItems":[]}`,
		"DELETE /api/households/shopping/items":           `{"message":"ok"}`,
		"POST /api/households/shopping/lists/l1/recipe":   `{"id":"l1","name":"Groceries"}`,
		"GET /api/organizers/tools":                       `{"page":1,"per_page":-1,"total":1,"total_pages":1,"items":[{"id":"t1","name":"Pan","slug":"pan","onHand":false}]}`,
		"GET /api/households/mealplans": `{"page":1,"per_page":-1,"total":1,"total_pages":1,"items":[{"date":"2026-12-14",
			"entryType":"dinner","title":"","text":"","recipeId":"` + RecipeID + `","recipeScale":1,"id":7,"groupId":"g","userId":"u",
			"householdId":"h","recipe":` + recipeSummary + `}]}`,
		"GET /api/households/shopping/lists": `{"page":1,"per_page":-1,"total":1,"total_pages":1,"items":[{"id":"l1","name":"Groceries",
			"groupId":"g","userId":"u","householdId":"h","recipeReferences":[],"labelSettings":[]}]}`,
		"GET /api/households/shopping/lists/l1": `{"id":"l1","name":"Groceries","groupId":"g","userId":"u","householdId":"h",
			"listItems":[{"quantity":2,"unit":null,"food":{"id":"f1","name":"Spinach"},"note":"","display":"2 Spinach",
			"shoppingListId":"l1","checked":false,"position":0,"id":"i1","label":null,"recipeReferences":[]}],"recipeReferences":[]}`,
	}
}

const recipeSummary = `{"id":"` + RecipeID + `","userId":"u","householdId":"h","groupId":"g",
	"name":"Creamy spinach gnocchi","slug":"creamy-spinach-gnocchi","image":"UK5f","recipeServings":1,"recipeYieldQuantity":0,
	"recipeYield":null,"totalTime":"15 minutes","prepTime":null,"performTime":null,"description":"One pan, vegetarian.",
	"recipeCategory":[{"id":"c1","groupId":"g","name":"Main course","slug":"main-course"}],"tags":[],"tools":[],"rating":null,
	"orgURL":null,"dateAdded":"2026-12-13","dateUpdated":"2026-12-13T10:00:00"}`

const recipe = `{"id":"` + RecipeID + `","userId":"u","householdId":"h","groupId":"g",
	"name":"Creamy spinach gnocchi","slug":"creamy-spinach-gnocchi","recipeServings":1,"totalTime":"15 minutes",
	"description":"One pan, vegetarian.","recipeCategory":[],"tags":[],"tools":[],"rating":null,
	"recipeIngredient":[
		{"quantity":250,"unit":{"id":"u1","name":"gram","abbreviation":"g"},"food":{"id":"f2","name":"Gnocchi"},
		 "note":"fresh","display":"250 g Gnocchi (fresh)","title":null,"originalText":null,"referenceId":"r1","substitutions":[]},
		{"quantity":0,"unit":null,"food":{"id":"f3","name":"Salt"},"note":"","display":"Salt","title":null,"referenceId":"r2"}],
	"recipeInstructions":[{"id":"s1","title":"Fry","summary":null,"text":"Fry the gnocchi.","ingredientReferences":[{"referenceId":"r1"}],
		"noteReferences":[],"durationSeconds":null}],
	"nutrition":{"calories":"750","proteinContent":"30","fatContent":null},
	"settings":{"public":true},"assets":[],"notes":[{"title":"Tip","text":"Use frozen spinach in winter."}],"extras":{},"comments":[]}`
