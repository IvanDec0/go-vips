# Contributing

Thanks for helping improve go-vips. The project is a pure-Go image processing
library with a strict layered architecture and no external Go module
dependencies. It does not use CGo or libvips.

## Quick path

1. Use Go 1.22 or newer.
2. Make a focused change with tests and docs in the same commit.
3. Run `gofmt -l .`, `go vet ./...` and `go test ./... -count=1`.
4. Run `go test -race ./...` and `CGO_ENABLED=0 go test ./... -count=1` before
   opening a pull request.
5. Open a pull request describing the public behavior change and its
   verification commands.

## Development commands

```sh
gofmt -l .                      # must print nothing
go vet ./...                    # must pass
go test ./... -count=1
go test -race ./...
go test ./... -bench . -run '^$'
go test -fuzz=FuzzDetectFormat -fuzztime=10s ./vips
go test -fuzz=FuzzProbeMetadata -fuzztime=10s ./vips
go test -fuzz=FuzzScrubMetadata -fuzztime=10s ./vips
go test -fuzz=FuzzEditMetadata -fuzztime=10s ./vips
go run ./examples/basic /tmp/out.png
```

## Design rules

- **Dependencies:** standard library only; no external Go modules and no
  CGo. Do not reintroduce libvips or native bridges.
- **Layering:** `internal/core` is the pure Go domain model; `internal/raster`
  owns pixel buffers and algorithms; `internal/codec` owns decoders, encoders,
  EXIF and metadata; `internal/engine` orchestrates loading, pipelines,
  operations and capability probes; `vips/` is a thin public facade of aliases,
  constructors and options. Never leak internal package types through the
  public API; add aliases in `vips/types.go` instead. The repository root
  contains no Go files; module metadata and docs stay there, code lives in
  `vips/` and `internal/`.
- **Compatibility:** keep the existing exported surface working. New behavior
  is additive where practical; breaking changes require a changelog entry and
  maintainer approval.
- **Errors:** return typed errors wrapping the sentinels in `vips/errors.go`
  (`core/errors.go`); keep `errors.Is`/`errors.As` compatibility. Nil
  receivers should not panic.
- **Lifecycle:** `Image` handles own their raster buffer; `Close` is
  idempotent and finalizers are only a safety net. Public operations must not
  mutate a source `Image` behind its back; return new handles or clone first.
- **Optional operations:** probe operations with `IsOperationSupported` and
  formats with `IsLoadSupported`/`IsSaveSupported` before calling them; return
  `ErrUnsupportedOperation` or `ErrUnsupportedSave` for formats/codecs not
  implemented by the pure-Go engine.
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
- Use `t.Skip` for formats or operations the pure-Go engine does not
  implement rather than asserting on unsupported paths.
- Keep benchmarks deterministic and avoid external tools in unit tests.

## Commits and pull requests

Use Conventional Commit messages (`feat(scope): ...`, `fix(scope): ...`,
`docs: ...`, `test: ...`, `refactor(scope): ...`). Keep commits as reviewable
work units with tests and docs. Split large changes into focused pull requests
when possible.

## Reporting bugs

Include the Go version, OS/architecture, a minimal reproduction, expected and
actual behavior, the exact error output and the format probe results
(`IsLoadSupported`/`IsSaveSupported`/`TrySaveSupport`).

## License

By contributing, you agree that your contributions are licensed under the
project's MIT License (see [LICENSE](LICENSE)). No CLA is required; keep
existing copyright and license notices intact.
