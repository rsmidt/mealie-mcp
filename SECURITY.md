# Security policy

## Reporting a vulnerability

Please report vulnerabilities privately through
[GitHub's private vulnerability reporting](https://github.com/rsmidt/mealie-mcp/security/advisories/new),
not in public issues. You can expect an initial answer within a week.

## Supported versions

Only the latest release receives security fixes.

## Scope

mealie-mcp exposes a Mealie instance to MCP clients on the internet. In scope are, among others:

- accepting access tokens that are expired, forged, issued by another issuer, or issued for another
  audience or client
- reaching Mealie endpoints, or acting with permissions, beyond what the tools are documented to do
- leaking the Mealie API token or access tokens through responses or logs

Vulnerabilities in Mealie itself should be reported to the
[Mealie project](https://github.com/mealie-recipes/mealie/security).
