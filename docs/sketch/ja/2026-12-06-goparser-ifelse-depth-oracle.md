# goparser: ifelse chainのparse depth oracle

2026-12-06

## 対象

upstream `parseDepthTests` の `ifelse` 1件だけをexact generated-input oracleへ追加した。

```go
{name: "ifelse", format: "package main; func main() { «if true {} else » {} }", scope: true}
```

`scope` はobject resolution側なので今回も対象外である。対象にしたのは `TestParseDepthLimit` 側のsyntax parser depthだけである。

## upstreamとの照合

`ifelse` には `parseMultiplier` がないため、big側の繰り返し回数は `maxNestLev + 1 = 100001`、smallはそこから10を引いた `99991` である。

このformatは `if true {} else ` を繰り返す。展開後はblockの中へ入れ子になるのではなく、`else if` chainになる。upstream implementationでは、else後の `if` は `parseIfStmt` から直接 `parseIfStmt` を呼ぶ。`parseStmt` を通るのはchainの先頭だけなので、繰り返し1回あたりのdepth incrementは `parseIfStmt` 側の1だけになる。これが `parseMultiplier` なし、つまり1扱いになる理由である。

goparser側も `parse_if_stmt` のelse分岐から直接 `parse_if_stmt` を呼ぶ構成だった。`.gom` implementationの変更は不要だった。

生成入力の大きさはsmallが1599889 bytes、bigが1600049 bytesだった。

## oracle

`parser/oracle_test.go` に `TestParserDepthIfElseOracle` を追加した。既存の `splitDepthFormat` / `expandDepthFormat` / `compareParserDepthFile` を再利用し、small/big両方で次を比較する。

- reverse adapter経由のcomplete `go/ast`
- error position/message列

結果、small/bigともgom parserとstdlib `go/parser` が一致した。targeted testはsmall 1.45秒、big 0.82秒程度でpassedした。これはbehavior fixではなく、else-if recursion coverageのgap closureである。

## 観測

- `.gom` implementationの変更はなかったため、新しいGom言語/compiler/stdlibの不足は観測されなかった。
- `if` oracle追加時に入れた `oraclediff.Diff` のequality fast pathにより、100001個の `IfStmt` を持つ一致ASTでも実用的な時間で比較できた。新たなprocess問題は観測されなかった。
- generated artifactに差分はなかった。`.gomi` private claimの更新も不要だった。

## 検証

targeted検証:

```sh
cd goparser
go test ./parser -run '^TestParserDepthIfElseOracle$' -count=1 -v
```

結果はPASS。最終検証はrepo rootで `sh scripts/check-goparser.sh` を実行し、`gom test` 713 run / 0 failed / 1 skipped / warnings 0、`go test ./...` passed。upstream compiler commitは `15957dda784860a1f712d38cbc0359da10bff123`、runtime pseudo-versionは `v0.0.0-20261205210035-15957dda7848` である。skipは従来どおり意図的にinvalidなreal corpus fixtureである。
