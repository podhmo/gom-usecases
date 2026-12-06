# goast experiment

`go/ast` を Gom に移植する実験。第一段は Go 側のデータ構造と位置計算を
できるだけ忠実に写し、interface 型だけは Gom に直接ないため `Go.Any` で受ける。
後続の stacked PR で型表現を idiomatic な sum type へ分けてリファクタする。

現状は実験用モジュールであり、Go 標準ライブラリの drop-in replacement ではない。


2026-12-05 以降、このprojectは `podhmo/gom-usecases` repo内の `goparser/` として
latest `podhmo/gom` `main` に対してだけ開発・検証する。移行前の履歴と判断は
`../docs/sketch/ja/2026-12-05-goparser-repository-migration.md` を参照。

## Oracle diff CLI

1件のGo sourceについて、gom parserとstdlib `go/parser`のcomplete AST/error列を比較するには
repo内で次を実行する。

```sh
cd goparser
go run ./cmd/goparser-oracle -file /path/to/input.go
# stdinでもよい
printf 'package p\nvar x = 1\n' | go run ./cmd/goparser-oracle -mode parse-comments
```

一致すればexit 0で `match`、差分があればexit 1で `AST diff` / `error diff` を
`-stdlib +gom` 形式で出す。巨大なdiffは120 lines / 8192 bytesで打ち切る。
modeは `parse-comments`、`declaration-errors`、`all-errors`、
`package-clause-only`、`imports-only` をcomma区切りで指定できる。

## `gom inspect` wrapper

大きな `.gom` fileでconstructor/type occurrenceからdefinitionへ辿るには、lexical occurrenceを
`gom inspect peek-def` へ渡す小さいwrapperを使う。

```sh
cd goparser
go run ./cmd/goparser-inspect -gom ../.tmp-latest-gom/gom -root . refs parser/parser.gom TypeParamShape
go run ./cmd/goparser-inspect -gom ../.tmp-latest-gom/gom -root . defs parser/parser.gom ExprBad
```

`refs` はsemantically verifyできたoccurrenceとdefinitionを1行ずつ出し、`defs` はdefinitionをdedupeして出す。
`-format json` でmachine-readable output、`-max 0` でoccurrence数の上限を外せる。同じpackage unitのpositionsは
repeated `--loc` の1回のbatch inspectionへまとめるため、大きなfileでoccurrence数比例のcompiler process起動を避ける。
occurrence探索はlexicalなので、string中の同名文字列は候補に混ざり得るが、実際のdefinition解決は `gom inspect` 側に委ねる。comment中は候補から外す。
宣言名そのものもtype/constructorについては `gom inspect` のdeclaration hitとして解決される。

## Upstream corpus coverage audit

機械的に列挙できるupstream corpusのexact coverageを集計するには次を実行する。

```sh
cd goparser
go run ./cmd/goparser-coverage -root .
go run ./cmd/goparser-coverage -root . -format json
```

exact coverageは、upstream itemをtest実行時に機械的に列挙するかbyte-identicalなformat/nameで対応付け、
complete `go/ast` とerror position/message列を比較している場合だけに限る。
選択されたupstream regression input tableはtest実行時に機械抽出する場合だけexactに数え、
手で埋め込んだregression caseはexactには数えない。現状のprototypeは
`short_test.go`、`testdata/*.go2`、`testdata/*.src`、`parseDepthTests`、
selected regression input tables、4 package配下のreal Go filesだけを対象にする。
