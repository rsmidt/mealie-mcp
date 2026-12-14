# Contributing

Issues and pull requests are welcome. For larger changes, please open an issue first.

- `go test -race ./...` and `golangci-lint run` must pass.
- Commit messages and pull request titles follow [Conventional Commits](https://www.conventionalcommits.org);
  they drive the changelog and version numbers.
- Every tool is covered by a test against the fake Mealie in `internal/mealie/mealietest`, and by
  `TestAgainstMealie`, which runs against a real Mealie:

  ```sh
  docker run -d --rm -p 9000:9000 ghcr.io/mealie-recipes/mealie
  MEALIE_URL=http://localhost:9000 go test -tags integration -run TestAgainstMealie ./internal/tools/
  ```
