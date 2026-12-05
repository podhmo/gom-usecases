# goparser: Devin作業プロセス改善の第一段

2026-12-06

## 起点

`2026-12-06-goparser-devin-session-analysis.md` の結論では、corpus/error recovery系の作業で最も効く改善は次の2つだった。

1. temporaryなGo oracle debug harnessを乱造しないための `goparser oracle` CLI
2. oracle test failureの `reflect.DeepEqual + %#v` をやめ、structural diffを出すこと

今回はこの2件だけを実装した。coverage auditor、upstream sync checker、`gom inspect` wrapper、guide sync update modeはscopeを広げすぎないため今回は入れていない。

## 追加したもの

### `cmd/goparser-oracle`

`goparser/cmd/goparser-oracle` を追加した。fileまたはstdinのGo sourceをgom parserとstdlib `go/parser`でparseし、reverse adapter経由のcomplete `go/ast`とline-oriented error列を比較する。

```sh
cd goparser
go run ./cmd/goparser-oracle -file /path/to/input.go
printf 'package p\nvar x = 1\n' | go run ./cmd/goparser-oracle -mode parse-comments
```

一致すればexit 0で `match` を出す。差分があればexit 1で `AST diff` / `error diff` を `-stdlib +gom` 形式で出す。modeは `parse-comments`、`declaration-errors`、`all-errors`、`package-clause-only`、`imports-only` をcomma区切りで指定できる。

これはparser core logicではなくGo oracle adapter/toolなので、Goで書く方針に合っている。

### `internal/oraclediff`

`go-cmp` を使う `internal/oraclediff` を追加した。object resolutionはexperiment scope外なので、`ast.Object` / `ast.Scope` はdiff対象から外す。literal fieldの差分はpointer addressではなく `Value` などのfield名付きで出ることをunit testで確認した。

### parser oracle test failure

`parser/oracle_test.go` と `parser/corpus_test.go` の `reflect.DeepEqual + %#v` を `requireOracleMatch` へ置き換えた。失敗時は巨大な同型表示ではなく、`-want +got` のstructural diffが出る。error列も同じhelperでdiffする。

なお、この変更はtest failureの観測性だけを変えるもので、oracleの判定条件は変えていない。nil error列とempty error列は従来どおり区別する。

## 使い方の定着

 future sessionがtemporary harnessへ戻らないよう、次の2箇所へ手順を書いた。

- `goparser/README.md`
- `.devin/skills/goparser-dev/SKILL.md`

`.devin/skills/goparser-dev` はrepo固有運用の入口なので、単発mismatchではまずCLIを使うことを明記した。

## 検証

個別検証:

```sh
cd goparser
go test ./internal/oraclediff ./cmd/goparser-oracle
go test ./parser -count=1
printf 'package p\nvar x = 1\n' | go run ./cmd/goparser-oracle
printf 'package p\nvar x = \n' | go run ./cmd/goparser-oracle
```

いずれもpassed / `match`。invalidな recovered inputでもstdlibとgomのerror列・ASTが一致するcaseではexit 0になることを確認した。

最終検証はrepo rootで次を実行した。

```sh
GOM_BIN=/home/ubuntu/repos/gom-usecases/.tmp-latest-gom/gom GOM_MODULE_REF=15957dda784860a1f712d38cbc0359da10bff123 sh scripts/check-goparser.sh
```

結果は `gom test` 707 run / 0 failed / 1 skipped / warnings 0、`go test ./...` passed。`go test` には新規の `cmd/goparser-oracle` と `internal/oraclediff` も含まれる。scriptによる追加差分はなかった。

## 残りのprocess改善

analysis documentの優先度3以降は未実装である。

- upstream corpus coverage auditor
- upstream sync checker
- `gom inspect` symbol search/reference wrapper
- guide syncのupdate mode
- repo blueprintの整備
- session分析の定型化

特にcoverage auditorは今回のparse depth auditでも使える。ただしupstream corpusのどこまでを「exact coverage」と数えるかの判定ルールが必要なので、oracle CLIほど小さくない。別PRで要件を決める方がよい。
