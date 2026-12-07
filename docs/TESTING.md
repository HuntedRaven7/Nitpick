# Testing ladder

The image describes seven rungs. Each rung answers a different question and
gets its own package and command so a failure is attributable.

## Shape A — one package per rung (chosen)

```
test/integration   packages cooperate against a real temp git repo
test/e2e           built binary driven through a PTY
test/property      Go fuzz targets for parsers and path rules
test/simulation    scripted fake agent drives the UI model end to end
test/model         exhaustive state-machine exploration of screen transitions
test/proofs        bounded invariant checks with falsification cases
```

Shape B was in-package test files with build tags. Rejected: ownership blurs,
and CI cannot run one rung without compiling another.

## Tool choices

- Property tests use native `go test -fuzz`; no external property library.
- E2E uses the existing `script` PTY helper rather than a new pty dependency.
- Model tests enumerate an abstract screen/event model derived from
  `internal/ui/update.go`.
- Proofs are bounded exhaustive checks in Go, not a TLA+ toolchain: the repo
  has no model-checker dependency, and a failing falsification case is kept for
  every proof. Scope and bounds are stated in each proof file.

## Commands

`make test-ladder` runs every rung. Individual targets: `make integration`,
`make e2e-test`, `make property`, `make simulation`, `make model`, `make proofs`,
`make fuzz-smoke`.

## Non-goals

No new third-party test framework, no TLA+ installation in CI, and no changes
to product code except where a test exposes a real defect.
