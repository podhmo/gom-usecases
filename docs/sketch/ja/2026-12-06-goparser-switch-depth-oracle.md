# goparser: switch statementのparse depth oracle

2026-12-06

## 対象

upstream `parseDepthTests` の `switch` 1件だけをexact generated-input oracleへ追加した。

```go
{name: "switch", format: "package main; func main() { «switch { default: «» }»}", scope: true, scopeMultiplier: 2}
```

`scope` / `scopeMultiplier` はobject resolution側なので今回も対象外である。対象にしたのは `TestParseDepthLimit` 側のsyntax parser depthだけである。

## upstreamとの照合

`switch` には `parseMultiplier` がないため、big側の繰り返し回数は `maxNestLev + 1 = 100001`、smallはそこから10を引いた `99991` である。

depth incrementはupstream implementationで次の形になっている。

- `parseStmt` が `incNestLev` する
- `parseSwitchStmt` / `parseCaseClause` / `parseBlockStmt` 自体はincrementしない
- 入れ子の `switch` はcase body内statementとして再び `parseStmt` へ入る

したがってnested switch statement 1回あたりのdepth incrementは1である。goparser側も `parse_stmt` だけが `nest_enter` し、`parse_switch_stmt` / `parse_case_clause` / `parse_body` はincrementしない同じ構成だった。

生成入力の大きさはsmallが1999849 bytes、bigが2000049 bytesだった。

## 見つかったbehavior問題

最初のbig入力実行では、oracle mismatchではなくgom parserが終了しなかった。原因はnesting bailout後のstatement列反復だった。

1. `nest_enter` がlimit超過で `BailoutNesting` を立てる
2. `parse_stmt` はtokenを消費せず `BadStmt` を返す
3. その時点のtokenはまだ `SWITCH` なので、内側の `parse_stmt_list_loop` が停止条件へ進まず、bailout済みの `parse_stmt` を同じ位置で繰り返し呼ぶ

upstreamはpanicによる即時巻き戻しなのでこの反復へ戻らない。goparser側はpanic/recoverではなくexplicit stateでbailoutを表現しているため、loop側でもbailoutを停止条件として見る必要がある。今回は `parse_stmt_list_loop` だけを最小修正し、`bailout_active` なら蓄積済みstatement列を返すようにした。最終的な `ParseFile` 結果は従来どおりbailout時のempty file shapeなので、この途中ASTは外部観測されない。

## oracle

`parser/oracle_test.go` に `TestParserDepthSwitchOracle` を追加した。既存の `splitDepthFormat` / `expandDepthFormat` / `compareParserDepthFile` を再利用し、small/big両方で次を比較する。

- reverse adapter経由のcomplete `go/ast`
- error position/message列

修正後、small/bigともgom parserとstdlib `go/parser` が一致した。最終検証内のtargeted test時間はsmall 2.44秒、big 0.95秒だった。これはstatement recursion coverageのgap closureと、bailout後nonterminationのbehavior fixである。

## process改善の観測

今回は `cmd/goparser-oracle` とtest failureのstructural diffを先に使う方針へ従ったが、big入力では両者とも有用な失敗出力を出せなかった。理由はdiff生成やcomplete AST比較より前に、gom parser本体が終了しなかったためである。`reflect.DeepEqual` fast pathは成功時比較には有効だが、parserが返らないcaseでは観測手段として何も出ない。

small入力（99991回）はCLIで `match` となり、浅い入力でも1/2/3/10回は `match` だったため、通常の深いvalid入力のAST一致はCLIで確認できた。一方、big入力の原因特定にはtimeout中の実行状況とparser implementationの読み合わせが必要だった。巨大depth入力では「structural diffが読めるか」だけでなく「parserが終了しなければdiffへ到達しない」ことが調査上のgapになる。今回は無関係なregressionをcommitせず、実際のbugを最小修正した。

## Gom観測

- upstreamのpanic/recoverによる巻き戻しは、explicit bailout stateへ写すだけでは足りず、各反復構造がbailoutを停止条件として扱う必要がある。これはGomの不足というより、panicを使わないport方針に伴うinvariantである。
- 1行の条件追加でもformatで複数行へ割れ、その後の `//line` がずれるため、generated `parser.go` には大きな行番号差分が出た。generated artifactのchurnは読みにくいが、compiler outputなので手動では潰さなかった。
- `.gomi` private claimの更新は不要だった。

## 検証

targeted検証:

```sh
cd goparser
go test ./parser -run '^TestParserDepthSwitchOracle$' -count=1 -v
```

最終検証はrepo rootで `sh scripts/check-goparser.sh` を実行し、`gom test` 716 run / 0 failed / 1 skipped / warnings 0、`go test ./...` passed。upstream compiler commitは `15957dda784860a1f712d38cbc0359da10bff123`、runtime pseudo-versionは `v0.0.0-20261205210035-15957dda7848` である。skipは従来どおり意図的にinvalidなreal corpus fixtureである。
