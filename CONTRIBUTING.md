# Contributing to Auric

## Ground rules

- **No fake implementations.** If something is not implemented, leave
  it out and list it in README.md / ROADMAP.md as not yet
  implemented. Never write a stub that pretends to work, and never
  hardcode a demo response.
- **The whatsmeow boundary is hard.** Only
  `internal/infrastructure/whatsapp` may import `go.mau.fi/whatsmeow`
  (and its subpackages). Verify with:
  `grep -rn 'go.mau.fi/whatsmeow' --include='*.go' internal cmd`
  — matches must only be inside that package. No protobuf or
  whatsmeow type may leak above it: domain types are plain Go structs
  with string JIDs.
- **Pure-Go SQLite only.** `modernc.org/sqlite`, driver `sqlite`. No
  CGO, no `mattn/go-sqlite3`.
- **Stdlib `log/slog` only** for structured logging. No new logging
  framework.
- **No new external dependencies without a reason** written in a code
  comment or the README.
- **Original work.** No copied branding, UI, or code from whatsmeow,
  HyperMeow, or WhatsGo.

## Development

Requires Go 1.27 (module says `go 1.26`).

```sh
make setup        # go mod download + go mod tidy
make build        # binaries in bin/
make test         # go test ./...
make test-race    # go test -race ./...
make vet          # go vet ./...
make fmt          # gofmt -l -w . + vet
make run          # run the server on :8080
```

Run tests in a **clean environment**: leaked `AURIC_*` variables can
change config defaults under test (config tests use `t.Setenv`).
CI runs with `env -i`. If a test fails only in your shell, check
`env | grep AURIC_` before touching the test.

## Before submitting

- `go build ./...`, `go vet ./...`, `gofmt -l .` (must print
  nothing), `go test ./...`, `go test -race ./...` — all green, in a
  clean environment.
- Tests for new behaviour; fakes for the `Engine` interface live in
  `_test.go` files only — never in non-test code.
- Update the docs that describe what you changed: README.md (the
  implemented / not-implemented lists must stay honest), ROADMAP.md,
  ARCHITECTURE.md / DATABASE.md / SECURITY.md as applicable, and
  CHANGELOG.md.
- Keep commits logical and small (foundations, engine,
  transport/commands, docs/CI, …), with messages that say what and
  why.

## Layout

See README.md "Project layout" and ARCHITECTURE.md. File ownership
from the Phase 1 build (config/database/domain/events, whatsapp
adapter, transport/cmd, verification/docs) is history, not a rule —
but the package boundaries are: do not move the whatsmeow boundary,
do not bypass the event processor's ACK path, and do not mix the two
SQLite files.
