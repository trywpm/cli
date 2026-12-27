# wpm

Go package manager for WordPress plugins and themes. Cobra-based CLI, binary
name `wpm`. See `@README.md` for the user-facing overview.

**This is a Go project.** `package.json`, `bun.lock`, and `node_modules/` exist
only to vendor `oxfmt` for Markdown/JSON/YAML formatting. Never propose
JavaScript for runtime code, and never add a Node dep for anything but
formatting.

## Commands

- Format Go: `golangci-lint fmt` — **never** call `go fmt`, `gofmt`, or
  `gofumpt` directly. Project `gci` order, `gofumpt` rules, and
  `interface{} → any` rewrite all flow through this command.
- Format non-Go: `bunx oxfmt`
- Test with race detector (required for `pkg/pm/installer` or
  `pkg/pm/resolution` work): `go test -race ./...`. Neither package has tests of
  its own yet, so a green run does not cover them until you add one.
- Regenerate CLI reference docs: `./scripts/docs/generate-md`

## Layout

Three-layer separation — do not collapse layers for convenience:

- `cmd/` — entrypoints only
- `cli/` — arg parsing, output, error→exit-code mapping. Commands registered in
  `cli/command/commands/commands.go`. **The `cli/` layer must not contain
  package-manager logic** — it builds an options struct and delegates to `pkg/`.
- `pkg/` — everything else. The package-manager engine is `pkg/pm/`; small
  shared helpers get their own `pkg/<name>/`.

## Project conventions

- **No `fmt.Printf`/`Println` in `pkg/`.** Return values or use `pkg/output` /
  `pkg/progress` so the CLI can honor `--verbose` and future JSON output.
  `forbidigo` enforces.
- **Errors:** never `panic()` outside `main`. Wrap with `%w`. Inspect with
  `errors.Is` / `errors.As` — never string-match error messages.
- **Concurrency:** use `golang.org/x/sync/errgroup`. Always honor
  `context.Context` cancellation.
- **CLI reference docs** (`docs/reference/cli/*.md`) have an auto-generated
  marker block (`<!---MARKER_GEN_START-->` / `<!---MARKER_GEN_END-->`). **Never
  edit inside the markers.** Only `## Description` and `## Examples` are read by
  the generator — don't add other top-level `##` headings. Full conventions and
  workflow: `@docs/README.md`.

## Testing

- **Append tests to the existing `_test.go`** for the code you're changing.
  Create a new test file only when adding a new source file with no natural test
  home.
- **Verify the test actually tests your change.** A passing test that would also
  pass on `origin/main` isn't testing your fix:

  ```sh
  git stash
  go test -run TestName ./path/to/pkg   # should FAIL
  git stash pop
  go test -run TestName ./path/to/pkg   # should PASS
  ```

  If it passes in both states, rewrite the test.

- **Never use `time.Sleep` to wait for a condition.** Use channels,
  `sync.WaitGroup`, `context` deadlines, or bounded polling against the actual
  condition.
- Mock the registry with `net/http/httptest`. Existing patterns: `pkg/api/`,
  `cli/command/disttag/`.
- For CLI output assertions, drive through `cli/command.Cli` and capture `Out()`
  / `Err()`. Don't touch global state.

## Git & remote operations

- **Explicit ask → do it.** "Commit", "push", "open a PR" — perform the
  operation and report what was done. Don't re-ask.
- **Ambiguous ask → confirm first.** If changes were described but no
  push/PR/tag word appeared, confirm before any remote-write operation. Never
  stage or commit unless asked.
- **Never push directly to `main`.** Always open a PR.
- **Never bypass safety controls**: no `--no-verify`, no force-push to shared
  branches, no skipping signature verification.
- Issue / PR numbers in tests, comments and commits must be real, never
  placeholders.
- Branch names: any reasonable name. Attribution belongs in the PR body.

## Deeper context — fetch when relevant

Project documentation is hosted at <https://wpm.so/docs>. Do not preload these;
fetch on demand when the task touches the area.

- **Discover what's available**: <https://wpm.so/docs/sitemap.xml>
- **Read a page as markdown** — transform the URL:

  ```
  page:  https://wpm.so/docs/fundamentals/dependencies
  md:    https://wpm.so/docs/llms.mdx/docs/fundamentals/dependencies/content.md
  ```

Typical triggers: `wpm.json` schema or scripts work → fundamentals docs;
registry/auth/tokens → registry docs; resolution or lockfile semantics →
resolution docs; signature verification → signatures docs.

## Gotchas

1. **Project root**: don't assume `os.Getwd()` is the `wpm.json` root in nested
   package logic. Walk up, or accept the root as a parameter.
2. **`wpm.json` field changes** require all of: update `Config` in
   `pkg/pm/wpmjson/wpmjson.go` (new types go in `types/`, limits in
   `validator/`), update `schema.json`, `README.md` and `docs/`, add a manifest
   test case.
3. **Untrusted archives**: `pkg/archive` and `pkg/pm/installer` extract registry
   content. Zip Slip is a real risk — reuse the existing extraction helpers,
   don't reimplement.
