# Development

```sh
make help              # list the targets
make ui                # build the embedded UI into frontend/dist
make build             # bin/tiles, with whatever is in frontend/dist
make run               # go run ./cmd/tiles, configured by the environment and .env
make test              # Go tests with -race -shuffle=on, then the UI's vitest tests
make cover             # coverage profile, report only
make lint              # golangci-lint v2 (.golangci.yaml, the shared TMD config) and oxlint for the UI
make fmt               # format Go and UI; make fmt-check fails on unformatted files
make vuln              # govulncheck
make tidy              # go mod tidy
make check             # lint, vuln and test: what CI runs
./actions.sh           # the CI workflow's jobs, locally, without release or deploy (-l lists them)
make docker            # build the container image
make hooks             # enable the git pre-commit hook (once per clone)
make clean             # remove build output and coverage
```

The Go targets create an empty `frontend/dist` placeholder when there is no UI build yet, so `build`, `run`, `cover`
and `vuln` don't need Node; `lint`, `fmt`, `fmt-check` and `test` also check the UI and install its packages first
(Node 26). For the UI's dev server (`npm --prefix frontend run dev`), run the server with `HTTP_ADDR=:8085`, where it
proxies the API; see [`frontend/README.md`](https://github.com/Nils-witt/TMD-Tiles/blob/main/frontend/README.md). [`API.http`](https://github.com/Nils-witt/TMD-Tiles/blob/main/API.http) has example requests.

The PostgreSQL tests in `internal/infrastructure/postgres` and the router's in `internal/delivery/http` are skipped
unless `TEST_DATABASE_URL` points at a throwaway PostgreSQL. They write data and never clean up, and the migration
tests create and drop databases of their own, so its user needs `CREATEDB`. CI runs them against a PostgreSQL 17
service. `TEST_ADDRESS_URL` with
`TEST_ADDRESS_TOKEN` (a throwaway address-serv instance) turns on `addresssync`'s integration test.

The code follows the clean-architecture layout of every TMD service (`internal/domain`, `internal/usecase`,
`internal/infrastructure`, `internal/delivery/http`); [Architecture](architecture.md) describes the packages and
[`CLAUDE.md`](https://github.com/Nils-witt/TMD-Tiles/blob/main/CLAUDE.md) the conventions.

## Pre-commit hook

`make hooks` points git at the versioned hooks in [`.githooks/`](https://github.com/Nils-witt/TMD-Tiles/blob/main/.githooks/pre-commit). On every commit the hook checks
the staged files:

| Check | What it does |
|---|---|
| Hygiene | trailing whitespace and conflict markers, missing final newline, files over 1 MiB, YAML syntax (`tools/yamlcheck`) |
| Secrets | rejects `.env*` (except `.env.example`) and key files. Uses [gitleaks](https://github.com/gitleaks/gitleaks) if installed, otherwise built-in patterns |
| Go (only when Go files changed) | `go mod tidy -diff`, `golangci-lint fmt --diff`, `golangci-lint run`, `go test -short ./...` |
| UI (only when `frontend/` changed) | oxlint, Prettier on the staged UI files, `tsc -b` and the vitest tests |

Run the checks without committing via `./.githooks/pre-commit`, and skip them once with `git commit --no-verify`.

## Database diagram

[`docs/development/database.dbml`](https://github.com/Nils-witt/TMD-Tiles/blob/main/docs/development/database.dbml) describes the tables and their relationships in [DBML](https://dbml.dbdiagram.io/docs/). Paste it into [dbdiagram.io](https://dbdiagram.io/d) to see the diagram. It shows the schema after the last migration; a new migration changes it in the same commit.

## CI

CI runs `go mod verify` and `go mod tidy -diff`, the Go build and race tests, golangci-lint and govulncheck, the UI's
format check, lint, tests and build, and CodeQL; the Docker workflow builds the image and scans it with Trivy. CI also
compares the shared section of `CLAUDE.md` with the TMD root's copy. The TMD repository is private, so the check reads
it with the Actions secret `TMD_ROOT_TOKEN`, a fine-grained token that can only read Nils-witt/TMD's contents.
Dependabot runs get no Actions secrets and skip the comparison.
