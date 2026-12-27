# Changelog

## [0.3.0](https://github.com/rsmidt/mealie-mcp/compare/v0.2.0...v0.3.0) (2026-12-27)


### Features

* let users upload a photo as a recipe's image through a one-time link ([27e1f15](https://github.com/rsmidt/mealie-mcp/commit/27e1f154bb9cd212f65eed164f490607554bab2a))

## [0.2.0](https://github.com/rsmidt/mealie-mcp/compare/v0.1.1...v0.2.0) (2026-12-15)


### Features

* add prompts for adding a recipe and planning a week ([099608f](https://github.com/rsmidt/mealie-mcp/commit/099608f986d58a6ae02949633553ce38fe9e8d2e))
* ask the user to confirm deleting a recipe ([cdc240d](https://github.com/rsmidt/mealie-mcp/commit/cdc240d02ee7e7b27441a29e1406b0307bde5067))

## [0.1.1](https://github.com/rsmidt/mealie-mcp/compare/v0.1.0...v0.1.1) (2026-12-14)


### Bug Fixes

* **chart:** keep build metadata out of label values ([4f11ce2](https://github.com/rsmidt/mealie-mcp/commit/4f11ce278ad16da914d10967972ff5188f86a2de))

## 0.1.0 (2026-12-14)


### Features

* add Helm chart ([4c41061](https://github.com/rsmidt/mealie-mcp/commit/4c41061b8684e573ba454e5b1ac753d01b3b8c63))
* add read-only tools for recipes, meal plans and shopping lists ([e97d433](https://github.com/rsmidt/mealie-mcp/commit/e97d43385496d11144a240b768ab8106167cd506))
* add recipe search tool backed by the Mealie API ([0f52319](https://github.com/rsmidt/mealie-mcp/commit/0f52319905dd2161343fd65f52b6ab65606e4479))
* add tools that change recipes, foods, meal plans and shopping lists ([5fa909a](https://github.com/rsmidt/mealie-mcp/commit/5fa909a47a52fe17737fde43c3c8411610f58731))
* **auth:** require the mealie:write scope for tools that change data ([be6755b](https://github.com/rsmidt/mealie-mcp/commit/be6755ba3f476ff02303a0abc67f6aac4a1a1b5d))
* **auth:** verify signatures with a rate-limited key set ([7751f05](https://github.com/rsmidt/mealie-mcp/commit/7751f058a3eef6d1b5818aed394a11c9f69792be))
* log, measure and rate-limit tool calls ([bdf5ac1](https://github.com/rsmidt/mealie-mcp/commit/bdf5ac142d775f4b552f5517f2ff30994d9647a8))
* **mealie:** add endpoints for changing recipes, foods, meal plans and shopping lists ([d45326c](https://github.com/rsmidt/mealie-mcp/commit/d45326cea4df8ec35ed212186b470c5049c5ab8b))
* serve MCP over HTTP behind OAuth bearer token validation ([16c6d48](https://github.com/rsmidt/mealie-mcp/commit/16c6d485775d35c8d034890e828152edff4a99ea))


### Bug Fixes

* **deps:** update module github.com/go-jose/go-jose/v4 to v4.1.9 ([#1](https://github.com/rsmidt/mealie-mcp/issues/1)) ([3f5341c](https://github.com/rsmidt/mealie-mcp/commit/3f5341c9018141e68caf646b713c85f45511a808))
* **deps:** update module golang.org/x/time to v0.16.0 ([#2](https://github.com/rsmidt/mealie-mcp/issues/2)) ([bf3c251](https://github.com/rsmidt/mealie-mcp/commit/bf3c251cc5a128db1b9259fb05a23ed14578201d))
* log refused write calls and leave out the MCP library's per-request logs ([36f141d](https://github.com/rsmidt/mealie-mcp/commit/36f141d2e2f5c5770486340de47110840d697914))
* log the Mealie version as a string ([c7cd13f](https://github.com/rsmidt/mealie-mcp/commit/c7cd13ff4b7cf8c20e54f06fd6b3a83e445defe8))
