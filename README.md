# mealie-mcp

An [MCP](https://modelcontextprotocol.io) server for [Mealie](https://mealie.io), built to be exposed
on the internet and used as a remote connector from Claude and other MCP clients.

The server is an OAuth 2.1 resource server. It does not log anyone in itself: clients obtain access
tokens from your OpenID Connect provider (tested with authentik), and the server validates them
against the provider's published keys. Mealie is accessed with a single API token that never leaves
the server.

> Early development. Only recipe search is implemented so far.

## Configuration

| Variable | Description |
| --- | --- |
| `RESOURCE_URL` | Public URL of the MCP endpoint, e.g. `https://mealie-mcp.example.com/mcp`. Access tokens must carry it in `aud`. |
| `OIDC_ISSUER` | Issuer URL of the OpenID Connect provider. |
| `OIDC_ALLOWED_CLIENT_IDS` | Comma-separated OAuth client IDs whose tokens are accepted (`azp` claim). |
| `MEALIE_URL` | Base URL of Mealie, e.g. `http://mealie:9000`. |
| `MEALIE_TOKEN` / `MEALIE_TOKEN_FILE` | Mealie API token, or a file containing it. |
| `LISTEN_ADDR` | Listen address, default `:8080`. |

Tokens need the `mealie:read` scope; `mealie:write` implies it.

## License

Apache-2.0
