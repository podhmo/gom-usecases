---
name: goparser-dev
description: Operational knowledge for the goparser use-case project in gom-usecases — latest-only Gom toolchain sync, generated artifact refresh, oracle tests, and documentation layout. Use when editing or validating goparser.
---

# goparser development

`goparser/` rewrites Go's scanner / AST / parser in Gom. The Go standard
library is the oracle. The main purpose is to measure Gom language, compiler,
stdlib, and Go-interop fit; preserving exact upstream API compatibility is
secondary.

## Latest-only sync

This repository supports only latest `podhmo/gom` `main`. From the repo root:

```sh
sh scripts/check-goparser.sh
```

The script updates `goparser/go.mod` to the current `main` pseudo-version,
copies embedded `gom-agent-guide` and `idiomatic-gom` into `.devin/skills`,
formats `.gom` sources, regenerates generated Go, and runs the test suites.
Commit all changes produced by the script. `GOM_BIN=/path/to/gom` may be used
to reuse a locally built latest compiler.

Before the full mutating sync, `sh scripts/check-goparser-sync.sh` performs a
read-only stale check. It compares current upstream `main`, the runtime
pseudo-version in `goparser/go.mod`, and the embedded guide copies under
`.devin/skills`, exiting 1 when anything is stale. If only the embedded guides
are stale, `sh scripts/check-goparser-sync.sh --update-guides` copies the
latest compiler's embedded guide output into `.devin/skills`; runtime and
generated-artifact sync still belong to `scripts/check-goparser.sh`.

## Oracle diff workflow

For a single parser mismatch, prefer the reusable oracle CLI over creating a
temporary Go debug program:

```sh
cd goparser
go run ./cmd/goparser-oracle -file /path/to/input.go
printf 'package p\nvar x = 1\n' | go run ./cmd/goparser-oracle -mode parse-comments
```

The CLI compares the complete `go/ast` after reverse-adapter conversion and
line-oriented error positions/messages. It prints `-stdlib +gom` structural
diffs and exits 1 when either differs. Parser oracle tests use the same
`internal/oraclediff` helper, so test failures should expose the first useful
field-level diff instead of `%#v` pointer-heavy dumps. Diff output is bounded
to 120 lines / 8192 bytes so large recovery mismatches do not flood logs or an
agent's context.

## `gom inspect` wrapper

When navigating a large `.gom` file during structural modernization, use the
small wrapper instead of calculating many `FILE:LINE:COL` positions by hand:

```sh
cd goparser
go run ./cmd/goparser-inspect -gom ../.tmp-latest-gom/gom -root . refs parser/parser.gom TypeParamShape
go run ./cmd/goparser-inspect -gom ../.tmp-latest-gom/gom -root . defs parser/parser.gom ExprBad
```

`refs` lists semantically verified occurrences with their definitions; `defs`
deduplicates the target definitions. The occurrence scan is lexical, while the
semantic decision is delegated to `gom inspect peek-def`. Plain text in strings
and declaration-name positions can therefore appear in lexical counts but not in
matched output. Use `-max 0` when truncation hides occurrences, and `-format json`
when the result feeds another tool.

## Upstream corpus coverage audit

Use the small coverage auditor when asking how much of the machine-enumerable
upstream parser corpus is exactly mirrored:

```sh
cd goparser
go run ./cmd/goparser-coverage -root .
go run ./cmd/goparser-coverage -root . -format json
```

Exact coverage is conservative: the upstream item must be mechanically
enumerated or byte-identically matched, and the oracle must compare the complete
`go/ast` plus exact error positions/messages when errors are part of the
corpus. Selected upstream regression input tables are counted when they are
mechanically extracted at test time; manually embedded regression cases are
useful regression coverage but remain outside exact coverage in this report.

## Generated artifacts

Generated `.go` and `externs.go` files are committed. Regenerate from the
`goparser/` module directory through the script rather than invoking the
compiler from another working directory.

`.gomi` files are positive-only interface boundaries. Make an implementation
member public by declaring it in the `.gomi`; hide one by omitting or removing
that declaration. Do not add new `//gom:private` claims. Regenerate public
signatures with `gom info` when they change, using Gom v0.2.0 or newer.

## Documentation

Observations about feature sufficiency, missing features, bugs, workarounds,
and things that worked well belong in `docs/sketch/ja/`. Historical memos use
the original `goast` name; that is intentional because they record the
pre-migration experiment.
