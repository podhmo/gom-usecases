# goparser: if statementのparse depth oracle

2026-12-06

## 対象

upstream `parseDepthTests` の `if` 1件だけをexact generated-input oracleへ追加した。

```go
{name: "if", format: "package main; func main() { «if true { «» }»}", parseMultiplier: 2, scope: true, scopeMultiplier: 2}
```

`scope` / `scopeMultiplier` はobject resolution側なので今回も対象外である。対象にしたのは `TestParseDepthLimit` 側のsyntax parser depthだけである。

## upstreamとの照合

upstreamの `maxNestLev` は100000で、`TestParseDepthLimit` はbig側の繰り返し回数を `maxNestLev + 1` から `parseMultiplier` で整数除算する。`if` は `parseMultiplier: 2` なので、bigは `(100000 + 1) / 2 = 50000` 回、smallはそこから10を引いた49990回である。

depth incrementはupstream implementationで次の形になっている。

- `parseStmt` が `incNestLev` する
- `parseIfStmt` も `incNestLev` する
- `parseBlockStmt` 自体はincrementしないが、入れ子の `if` はblock内statementとして再び `parseStmt` へ入る

したがってAST上は `IfStmt` と `BlockStmt` が交互に増え、depth counter上も1回の繰り返しあたり2増える。goparser側も `parse_stmt` と `parse_if_stmt` がそれぞれ `nest_enter` し、`parse_body` 側では直接incrementしない同じ構成だった。

生成入力の大きさはsmallが599909 bytes、bigが600029 bytesだった。

## 追加したoracle

`parser/oracle_test.go` に `TestParserDepthIfOracle` を追加した。`array` で入れた `splitDepthFormat` / `expandDepthFormat` / `compareParserDepthFile` を再利用し、small/big両方で次を比較する。

- reverse adapter経由のcomplete `go/ast`
- error position/message列

modeは既存helper経由で `ParseComments` にstdlib側 `SkipObjectResolution` を合わせる。object resolutionはexperiment scope外なので、stdlib側の `File.Scope` は従来どおり比較対象から外している。

結果、small/bigともgom parserとstdlib `go/parser` が一致した。`.gom` parser implementationには変更を入れていない。これはbehavior fixではなく、statement recursion coverageのgap closureである。

## process改善の観測

今回の作業では、改善済みのstructural diffそのものにperformance上の不足が見つかった。

最初の `TestParserDepthIfOracle` 実行は、parser本体やadapterではなく `oraclediff.Diff` 内の `cmp.Diff` を実行したまま10分でtest timeoutした。対象は深く入れ子になった**一致しているはずの**ASTである。`cmp.Diff` は差分がなくてもstructural comparisonを行い、`BlockStmt.List` のような1要素slice/interface chainを辿るcostが大きい。diff出力を120 lines / 8192 bytesへboundしても、比較計算自体はboundされない。

そこで `oraclediff.Diff` に `reflect.DeepEqual` のfast pathを入れた。一致時はdiff生成をskipし、不一致時だけ従来どおり `go-cmp` のstructural diffを作る。これは判定条件を緩めるものではなく、`reflect.DeepEqual` がtrueなら`go-cmp`でも差分が出ないケースを先に返すだけである。object-resolution fieldをcmp側でignoreしている関係で、falseの場合は従来どおりcmp側の結果を正にする。

修正後のtargeted testは `small` 0.75-0.82秒、`big` 0.55-0.58秒程度でpassedした。`cmd/goparser-oracle` でも生成したsmall/big inputに対して `match` を確認した。

観測としては、失敗時のstructural diffは有効だが、巨大な深いASTでは成功時に無条件で`cmp.Diff`へ入れてはいけない、ということである。不一致時の比較cost自体は今回のfast pathでは下がらないので、今後さらに大きなdepth caseでmismatchが出たときは調査時間が問題になり得る。ただし少なくとも今回のcoverage追加に必要な成功時検証は実用的な時間へ戻った。

## Gom観測

- `.gom` implementationの変更はなかったため、新しいGom言語/compiler/stdlibの不足は観測されなかった。
- 今回詰まったのはGomではなくGo oracle test helper側のperformanceだった。temporary harnessは作らず、既存の `cmd/goparser-oracle` とtest helperで確認できた。
- generated artifactに差分はなかった。`.gomi` private claimの更新も不要だった。

## 検証

targeted検証:

```sh
cd goparser
go test ./internal/oraclediff ./cmd/goparser-oracle
go test ./parser -run '^TestParserDepthIfOracle$' -count=1 -v
```

最終検証はrepo rootで `sh scripts/check-goparser.sh` を実行した。upstream compiler commitは `15957dda784860a1f712d38cbc0359da10bff123`、runtime pseudo-versionは `v0.0.0-20261205210035-15957dda7848` である。結果は `gom test` 710 run / 0 failed / 1 skipped / warnings 0、`go test ./...` passed。skipは従来どおり意図的にinvalidなreal corpus fixtureである。
