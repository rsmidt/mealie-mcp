# mealie-mcp

An [MCP](https://modelcontextprotocol.io) server for [Mealie](https://mealie.io), built to be exposed
on the internet and used as a remote connector from Claude and other MCP clients.

The server is an OAuth 2.1 resource server. It does not log anyone in itself: clients obtain access
tokens from your OpenID Connect provider, and the server validates them against the provider's
published keys. Mealie is accessed with a single API token that never leaves the server.

## Tools

Reading, with the `mealie:read` scope:

| Tool | Description |
| --- | --- |
| `search_recipes` | Search recipes by text, categories and tags |
| `get_recipe` | A recipe with ingredients, instructions, notes and nutrition |
| `match_foods`, `match_units` | Find existing foods and units, including aliases |
| `list_categories`, `list_tags`, `list_tools` | All recipe categories, tags and kitchen tools |
| `get_mealplan` | Meal plan entries for a date range |
| `list_shopping_lists`, `get_shopping_list` | Shopping lists and their items |

Changing data, with the `mealie:write` scope, which implies `mealie:read`:

| Tool | Description |
| --- | --- |
| `create_recipe`, `update_recipe` | Recipes with ingredients linked to existing foods and units, instructions, notes, nutrition, categories, tags and tools |
| `delete_recipe` | Delete a recipe, after the user confirms it in clients that support elicitation (protocol 2026-07-28) |
| `import_recipe_from_url`, `set_recipe_image_from_url` | Let Mealie fetch a recipe or an image from the web |
| `get_recipe_image_upload_link` | A link, valid for 15 minutes and usable once, where the user uploads a photo as the recipe's image |
| `create_food`, `create_unit` | Add foods and units, refusing duplicates of existing names and aliases |
| `add_mealplan_entry`, `remove_mealplan_entry` | Plan recipes or free-text meals |
| `add_shopping_items`, `add_recipe_to_shopping_list`, `check_shopping_items`, `remove_shopping_items` | Manage shopping lists |

Recipes reference foods and units by name, and unknown names are an error instead of being created
on the fly, so the food and unit lists do not fill up with near-duplicates. Clients that only got
`mealie:read` receive `403 insufficient_scope` when calling a changing tool, which prompts MCP
clients such as Claude to ask the user for the additional permission.

Prompts, which clients such as Claude offer as commands:

| Prompt | Description |
| --- | --- |
| `add_recipe` | Add a recipe from a web page or text in the style of the existing recipes, with ingredients linked to existing foods and units |
| `plan_week` | Propose a week of meals, and add them to the meal plan once approved |

## Requirements

- Mealie 2.8 or later; every release is tested against 2.8, 3.0 and the latest 3.x. 3.31 or later
  is recommended, earlier versions have known security issues.
- An OpenID Connect provider that issues JWT access tokens and lets you set their `aud` claim to the
  URL of this server, and an OAuth client registered there for each MCP client.
  See [docs/authentik.md](docs/authentik.md).
- A dedicated, non-admin Mealie user for the API token. The server refuses to run with an admin
  token. Give the user the "can organize" permission so it can create foods, units and tags.

## Installation

The Helm chart is published as an OCI artifact. Create a secret with the Mealie API token, then:

```sh
VERSION=0.2.0 # x-release-please-version
kubectl create secret generic mealie-mcp --from-literal=MEALIE_TOKEN=...
helm install mealie-mcp oci://ghcr.io/rsmidt/charts/mealie-mcp --version "$VERSION" \
  --set resourceURL=https://mealie-mcp.example.com/mcp \
  --set oidc.issuer=https://login.example.com/application/o/mealie-mcp/ \
  --set oidc.allowedClientIDs=<client id> \
  --set mealie.url=http://mealie.mealie.svc:9000 \
  --set mealie.existingSecret=mealie-mcp
```

See [values.yaml](charts/mealie-mcp/values.yaml) for the HTTPRoute, ServiceMonitor and other options.
Besides the MCP endpoint, the server answers on `/recipe-image/` (the image upload page) and on
`/.well-known/oauth-protected-resource`; a reverse proxy in front of it must forward all three.
The image is `ghcr.io/rsmidt/mealie-mcp`, for linux/amd64 and linux/arm64.

Images and charts of releases are signed with Sigstore and come with build provenance and an SPDX
SBOM:

```sh
cosign verify "ghcr.io/rsmidt/mealie-mcp:$VERSION" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  --certificate-identity https://github.com/rsmidt/mealie-mcp/.github/workflows/ci.yml@refs/heads/main
gh attestation verify "oci://ghcr.io/rsmidt/mealie-mcp:$VERSION" --repo rsmidt/mealie-mcp
```

The same works for `ghcr.io/rsmidt/charts/mealie-mcp:$VERSION`.

## Configuration

| Variable | Description |
| --- | --- |
| `RESOURCE_URL` | Public URL of the MCP endpoint, e.g. `https://mealie-mcp.example.com/mcp`. Access tokens must carry it in `aud`. |
| `OIDC_ISSUER` | Issuer URL of the OpenID Connect provider. |
| `OIDC_ALLOWED_CLIENT_IDS` | Comma-separated OAuth client IDs whose tokens are accepted (`azp` claim). |
| `MEALIE_URL` | Base URL of Mealie, e.g. `http://mealie:9000`. |
| `MEALIE_TOKEN` / `MEALIE_TOKEN_FILE` | Mealie API token, or a file containing it. |
| `LISTEN_ADDR` | Address of the MCP endpoint, default `:8080`. |
| `OPS_ADDR` | Address of `/livez`, `/readyz` and `/metrics`, default `:9090`. Do not expose it publicly. |

## Security

- Access tokens are verified locally: signature against the issuer's JWKS, `iss`, `exp`, `aud`
  (must contain `RESOURCE_URL`), `azp` (must be an allowed client) and scopes.
- Requests carrying a cross-origin browser `Origin` are rejected.
- Tool calls are rate limited per user and logged with the user's subject, email and client;
  calls that change data are logged with their arguments.
- `import_recipe_from_url` and `set_recipe_image_from_url` make Mealie fetch URLs. Mealie 3.26 and
  later refuse private addresses; on older versions, keep Mealie's outbound network restricted.
- Tools never read local files or forward arbitrary requests to Mealie; identifiers are validated
  before they are put into Mealie URLs.
- The image upload page at `/recipe-image/` needs no access token: its link, which only
  `get_recipe_image_upload_link` with the `mealie:write` scope hands out, is signed, names one
  recipe, expires after 15 minutes and works for one successful upload. Uploads are limited to
  10 MB and must be JPEG, PNG or WebP by their content. The signing key is created at startup, so
  restarting the server invalidates open links.

See [SECURITY.md](SECURITY.md) to report a vulnerability.

## License

Apache-2.0
