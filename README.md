# mealie-mcp

An [MCP](https://modelcontextprotocol.io) server for [Mealie](https://mealie.io), built to be exposed
on the internet and used as a remote connector from Claude and other MCP clients.

The server is an OAuth 2.1 resource server. It does not log anyone in itself: clients obtain access
tokens from your OpenID Connect provider, and the server validates them against the provider's
published keys. Mealie is accessed with a single API token that never leaves the server.

> Early development: the read-only tools are done, write tools and a Helm chart are next.

## Tools

| Tool | Description |
| --- | --- |
| `search_recipes` | Search recipes by text, categories and tags |
| `get_recipe` | A recipe with ingredients, instructions, notes and nutrition |
| `match_foods`, `match_units` | Find existing foods and units, including aliases |
| `list_categories`, `list_tags`, `list_tools` | All recipe categories, tags and kitchen tools |
| `get_mealplan` | Meal plan entries for a date range |
| `list_shopping_lists`, `get_shopping_list` | Shopping lists and their items |

All tools require the `mealie:read` scope. Write tools will require `mealie:write`, which implies
`mealie:read`.

## Requirements

- Mealie 2.8 or later. 3.31 or later is recommended, earlier versions have known security issues.
- An OpenID Connect provider that issues JWT access tokens and lets you set their `aud` claim to the
  URL of this server, and an OAuth client registered there for each MCP client.
  See [docs/authentik.md](docs/authentik.md).
- A dedicated, non-admin Mealie user for the API token. The server refuses to run with an admin
  token. Give the user the "can organize" permission so it can create foods, units and tags.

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
- Tool calls are rate limited per user and logged with the user's subject, email and client.
- Tools never read local files or forward arbitrary requests to Mealie; identifiers are validated
  before they are put into Mealie URLs.

See [SECURITY.md](SECURITY.md) to report a vulnerability.

## License

Apache-2.0
