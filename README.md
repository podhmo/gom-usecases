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

## Development

Run the latest-toolchain sync and checks from the repository root:

```sh
sh scripts/check-goparser.sh
```

The script clones and builds `podhmo/gom` at current `main` unless `GOM_BIN`
points at an existing compiler binary. It updates the runtime pseudo-version in
`goparser/go.mod`, copies the embedded `gom-agent-guide` / `idiomatic-gom`
skills into `.devin/skills`, formats `.gom` sources, regenerates generated Go,
and runs both Gom and Go tests. Commit all resulting changes together.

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
