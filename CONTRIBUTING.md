# Contributing

Thanks for helping improve go-vips. The project is a Go wrapper around
libvips with a strict layered architecture and no external Go module
dependencies.

## Quick path

1. Use Go 1.22 or newer and install libvips 8.18+ development headers
   (`pkg-config vips` must resolve).
2. Make a focused change with tests and docs in the same commit.
3. Run `gofmt -l .`, `go vet ./...` and `go test ./... -count=1`.
4. Run `go test -race ./...` before opening a pull request.
5. Open a pull request describing the public behavior change and its
   verification commands.

## Development setup

On Debian/Ubuntu:

```sh
sudo apt-get install -y libvips-dev pkg-config
```

On macOS with Homebrew:

```sh
brew install vips pkg-config
```

## Development commands

```sh
gofmt -l .                      # must print nothing
go vet ./...                    # must pass
go test ./... -count=1
go test -race ./...
go test ./... -bench . -run '^$'
go test -fuzz=FuzzDetectFormat -fuzztime=10s ./vips
go run ./examples/basic /tmp/out.webp
```

## Design rules

- **Dependencies:** standard library only; no external Go modules. libvips is
  reached exclusively through CGo in `internal/native`.
- **Layering:** `internal/core` is the pure Go domain model; `internal/native`
  is the only package that imports `C` and owns every libvips call;
  `internal/engine` orchestrates loading, pipelines, operations, encoders and
  capability probes; `vips/` is a thin public facade of aliases, constructors
  and options. Never leak C types or internal package types through the public
  API; add aliases in `vips/types.go` instead. The repository root contains no
  Go files; module metadata and docs stay there, code lives in `vips/` and
  `internal/`.
- **Compatibility:** keep the existing exported surface working. New behavior
  is additive where practical; breaking changes require a changelog entry and
  maintainer approval.
- **Errors:** return typed errors wrapping the sentinels in `vips/errors.go`
  (`core/errors.go`); keep `errors.Is`/`errors.As` compatibility. Nil
  receivers should not panic.
- **Lifecycle:** every native image reference must be released exactly once;
  use `Close`/`Unref` and keep finalizers only as a safety net. Public
  operations must not mutate a source `Image` behind its back.
- **Optional operations:** probe libvips operations with
  `IsOperationSupported` and formats with `IsLoadSupported`/`IsSaveSupported`
  before calling them; return `ErrUnsupportedOperation` or `ErrUnsupportedSave`
  instead of crashing when the linked libvips build lacks a codec or pango.
- **Documentation:** every exported identifier needs a doc comment explaining
  behavior, units and error conditions. Update `README.md` and `CHANGELOG.md`
  with user-visible changes.

## Tests

- Put tests in the same commit as the behavior they verify.
- Keep tests in the package whose layer they exercise; public facade contract
  tests, examples, fuzzing and benchmarks live in `vips/`.
- Prefer table-driven tests for multiple cases and explicit pixel/dimension
  assertions for image operations.
- Use `t.TempDir()` for file tests; never rely on the user's home directory.
- Skip optional codec/operation tests with `t.Skip` when the linked libvips
  build lacks the feature, rather than failing on a minimal build.
- Keep benchmarks deterministic and avoid external tools in unit tests.

## Commits and pull requests

Use Conventional Commit messages (`feat(scope): ...`, `fix(scope): ...`,
`docs: ...`, `test: ...`, `refactor(scope): ...`). Keep commits as reviewable
work units with tests and docs. Split large changes into focused pull requests
when possible.

## Reporting bugs

Include the Go version, OS/architecture, libvips version (`vips --version` or
`vips.Version()`), a minimal reproduction, expected and actual behavior, and
the exact error output. For codec issues, include `vips --vips-config` and the
format probe results.

## License

By contributing, you agree that your contributions are licensed under the
project's MIT License (see [LICENSE](LICENSE)). No CLA is required; keep
existing copyright and license notices intact.
