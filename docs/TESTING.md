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

## Relation to "Better testing for better software"

That article frames the modern pillars as Properties, Simulations, Proofs,
with Model-based Tests between simulation and proof. How this repo maps:

- **Properties** are stated explicitly in the fuzz targets: parser output has
  non-negative stats bounded by input size; a named draft path stays under
  `.nitpick/drafts`; a non-empty comment always produces an anchored prompt.
  Go's fuzzing is the generator: seeds define valid shapes, invalid shapes are
  skipped at the boundary, and the checker looks for a counter-example.
- **Simulations** use a scripted agent on PATH and a deterministic key
  sequence. Fault scenarios (non-zero exit, empty output) are part of the
  suite. This is not full deterministic simulation testing: the app still uses
  the real clock and real process scheduling, so a failing run is reproduced
  by the same script and key sequence, not by controlling time itself.
- **Model-based tests** check reachability and escape properties of the screen
  transition table, then fire a seeded command sequence at both the abstract
  model and the real UI model and compare the visible screen at each step. The
  oracle covers review, file view and delivery; modal overlays and the draft
  picker carry hidden state the coarse classifier cannot observe, so they are
  excluded rather than guessed at.
- **Proofs** are bounded exhaustive checks over finite domains (resolved/unset
  thread combinations, a fixed name set, one parsed diff). They establish the
  property only for those stated bounds and keep a falsification case for each
  checker. They are not machine-checked formal proofs in Lean/TLA+.

## Non-goals

No new third-party test framework, no TLA+ installation in CI, and no changes
to product code except where a test exposes a real defect. Full DST would
require externalising the clock and I/O in the application itself; that is a
larger design change than this rung warrants.
