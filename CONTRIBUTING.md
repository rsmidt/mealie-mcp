# Contributing

Issues and pull requests are welcome. For larger changes, please open an issue first.

- `go test -race ./...` and `golangci-lint run` must pass.
- Commit messages and pull request titles follow [Conventional Commits](https://www.conventionalcommits.org);
  they drive the changelog and version numbers.
- Every tool is covered by a test against the fake Mealie in `internal/mealie/mealietest`.
