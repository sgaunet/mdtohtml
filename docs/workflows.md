# Development Workflows

## Feature Development

1. Create a branch from `main`, such as `fix/validator-issue-171`.
2. Implement the change with its tests. Update the README if it describes the behavior.
3. Run `go test ./...`, `task lint` and `task integration`.
4. Commit with Conventional Commits, `type(scope): subject`, and `Closes #N` for an issue.
5. Open a pull request against `main`.

`task integration` starts with `task build`, which runs `go mod tidy`: check that `go.mod` and `go.sum` did not change by accident. It also deletes and recreates `results/`.

## Continuous Integration

| Workflow | Runs on | Does |
| --- | --- | --- |
| `tests.yml` | pushes to any branch, pull requests | `go test ./...`, then `task integration` |
| `linter.yml` | every push | `task lint` |
| `snapshot.yml` | every push | `task snapshot` (goreleaser, without publishing) |
| `vulnerability-scan.yml` | `main`, its pull requests, monthly | `govulncheck` |
| `coverage.yml` | `main` | coverage badge, with a limit of 70% |
| `release.yml` | any tag | `task release` |

The linter only runs on pushes, so pull requests from forks are not linted here: run `task lint` on them locally.

## Testing Strategy

- **Unit tests**: next to the code. `pkg/` is tested from the outside, `cmd/` through its commands.
- **Integration tests**: `tst/integration/testsuite-*.yml`, run by venom against the built binary.
- **Fuzzing**: `go test ./pkg/validator -run '^$' -fuzz FuzzLinter_Lint -fuzztime 20s` after a change to the linter.

## Release Process

Pushing any tag runs `task release` (goreleaser, configured in `.goreleaser.yml`). It publishes a GitHub release with the archives, the Linux packages and the checksums, pushes the Docker image to `ghcr.io/sgaunet/mdtohtml`, and updates the Homebrew cask in `sgaunet/homebrew-tools`, which needs the `HOMEBREW_TAP_TOKEN` secret. The version comes from the tag, through `cmd.Version`.

Test the configuration first with `task snapshot`, which writes to `dist/`.
