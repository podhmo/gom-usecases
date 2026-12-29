# gom-usecases

Real-world use-case projects for the [Gom](https://github.com/podhmo/gom)
language and toolchain. The repository is intentionally separate from the
compiler so experiments can carry oracle corpora, generated artifacts, and
larger application-shaped codebases without growing the compiler repository.

## Support policy

Only the latest `podhmo/gom` `main` branch is supported. There is no backwards
compatibility matrix for older compiler versions. CI builds the compiler from
current `main`, refreshes the embedded language guides, regenerates generated
Go artifacts, and expects the checkout to remain clean.

## Projects

- [`goparser/`](goparser/) — a Go scanner / AST / parser rewrite in Gom, with
  the Go standard library as the oracle. Fit notes and reproductions are in
  [`docs/sketch/ja`](docs/sketch/ja).
- [`mygo/`](mygo/) — native UI examples using [mygo](https://mygo.egoist.dev/)
  from Gom: a minimal counter and a todo list with input, dynamic rows, and
  reactive summaries.

## Development

Run the latest-toolchain sync and checks from the repository root:

```sh
sh scripts/check-goparser.sh
sh scripts/check-mygo.sh
```

Each script clones and builds `podhmo/gom` at current `main` unless `GOM_BIN`
points at an existing compiler binary. They update the runtime pseudo-version
in the project `go.mod`, format `.gom` sources, regenerate generated Go, and
run both Gom and Go tests. `check-goparser.sh` also copies the embedded
`gom-agent-guide` / `idiomatic-gom` skills into `.devin/skills`. Commit all
resulting changes together.

For a read-only stale check before running the full sync, use:

```sh
sh scripts/check-goparser-sync.sh
```

The sync checker compares current upstream `main`, the runtime pseudo-version
in `goparser/go.mod`, and the embedded guide copies under `.devin/skills`. By
default it exits 1 when any of them is stale and does not edit the checkout.
To update only the embedded guide copies from the latest compiler, use:

```sh
sh scripts/check-goparser-sync.sh --update-guides
```
