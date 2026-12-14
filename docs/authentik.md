# Using authentik as the authorization server

mealie-mcp needs access tokens whose `aud` claim is its own URL. authentik sets `aud` to the OAuth
client ID by default, so the scope mappings below override it.

## Provider

Create an OAuth2/OpenID provider and an application for it:

- **Client type:** confidential.
- **Redirect URIs:**
  - `https://claude.ai/api/mcp/auth_callback` (strict) for claude.ai.
  - `^http://localhost:[0-9]+/callback$` (regex) for Claude Code.
- **Grant types:** `authorization_code` and `refresh_token`. Providers created through the API or
  Terraform start without grant types, and authentik then rejects every authorization request.
- **Scopes:** the two mappings below and the default `offline_access` mapping, so clients receive
  refresh tokens.
- Bind a group or policy to the application to decide who may connect. Without a binding, every
  authentik user can.

One provider serves claude.ai and Claude Code alike. authentik gives every provider its own issuer,
and MCP clients only use the first authorization server a resource advertises.

## Scope mappings

Create two scope mappings, `mealie:read` and `mealie:write`, with this expression (use your URL):

```python
return {
    "aud": "https://mealie-mcp.example.com/mcp",
    "email": request.user.email,
}
```

The email is only used for the audit log.

## mealie-mcp

```sh
RESOURCE_URL=https://mealie-mcp.example.com/mcp
OIDC_ISSUER=https://authentik.example.com/application/o/<application slug>/
OIDC_ALLOWED_CLIENT_IDS=<client id>
```

## Connecting Claude

- **claude.ai:** Settings, Connectors, add a custom connector with the URL of the MCP endpoint, and
  enter the client ID and secret under the advanced settings.
- **Claude Code:**
  `claude mcp add --transport http mealie https://mealie-mcp.example.com/mcp --client-id <id> --client-secret`,
  then run `/mcp` to log in.
