# goparser: manual regression casesのexact coverage化

2026-12-06

## 目的

`2026-12-06-goparser-regression-provenance.md` の分類を使い、byte-identicalでtable抽出可能だったA分類24件だけをexact coverageへ移した。B分類のtest logic埋め込み8件とC分類の合成input 1件は無理に機械抽出せず、手で埋め込んだregression coverageとして残した。core scanner/parser/ast logicは変更していない。

## 移した対象

upstream `go/parser/parser_test.go` の次の5 testから、入力をtest実行時に機械抽出する。

| upstream test | 件数 | mode |
| --- | ---: | --- |
| `TestIncompleteSelection` | 2 | 0 |
| `TestIssue9979` | 10 | 0 |
| `TestRangePos` | 5 | 0 |
| `TestIssue59180` | 3 | `ParseComments` |
| `TestEmptyFileHasValidStartEnd` | 4 | 0 |
| **total** | **24** |  |

`TestParserOracleUpstreamRegressionCases` は先にこれらの動的抽出caseを追加し、その後に残り9件の手動埋め込みcaseを実行する。動的抽出case名は `incomplete selection input 0` のようなgenerated nameになった。元の手動case名は残していないが、upstream test名とindexから入力を追える。

## 実装

### `internal/upstreamcorpus`

`internal/upstreamcorpus.RegressionInputs` を追加した。これはupstream `parser_test.go`をGo ASTとして読み、対象test内の既知のtable shapeだけを入力列として返す。

- `TestIncompleteSelection` / `TestIssue9979`: direct rangeする`[]string` literal
- `TestRangePos` / `TestIssue59180`: `testcases := []string`へ代入されるliteral
- `TestEmptyFileHasValidStartEnd`: struct tableの`src` field

対象外のtest名、table shape変更、非string要素、空tableはerrorにする。部分抽出を黙ってcoverageとみなさないためである。

### oracle test

`goparser/parser/corpus_test.go` の `TestParserOracleUpstreamRegressionCases` では、上記5 testの入力を実行時に抽出し、各入力を従来どおり `compareParserMode` へ渡す。比較条件は変えていない。complete `go/ast` structural equalityとerror position/message列をstdlib `go/parser`と比較する。

手動埋め込みで残した9件は次である。

- `comment groups`
- `lead and line field comments`
- `file start end positions`
- `last line comment`
- `unterminated struct end`
- `type parameter paren constraint`
- `comment group with line directive`
- `both line and lead comments`
- `basic literal end with carriage return`

これらは入力がbyte-identicalでもtest logic埋め込みまたはconstant concatが必要であり、今回の小さい機械抽出scopeには入れなかった。特に `unterminated struct end` はupstream本来の断言が`token.File.Offset`寄り、`lead and line field comments` は`ast.FileExports`後も見るため、parser oracleへ移してもupstream test意図の一部しか写らない。

### coverage auditor

`goparser-coverage` に `parser_test.go regression input tables` categoryを追加した。初回集計では24項目中24項目がexactになった。全体集計は従来257項目から281項目へ増え、280 exact / 1 skippedになった。

```text
| parser_test.go regression input tables | 24 | 24 | 0 | 0 | 0 |
| **total** | **281** | **280** | **1** |  |  |
```

manual embedded regression casesはこのcategoryへ入らない。`goparser/README.md` と `.devin/skills/goparser-dev` の説明もそれに合わせて更新した。

## 観測

- Go ASTでupstream test sourceを読む抽出は小さく書けた。入力tableをdataとして扱うupstream testは機械追跡へ向く。
- 抽出を厳しいshape限定にすると、upstreamがtable構造を変えた場合にfalse positiveではなくtest failureになる。これはcoverage auditでは好ましい。
- exact coverage化したのは入力coverageであり、upstream testの assertion すべてを写したわけではない。ただし移した5 testでは、complete ASTとerror列のoracle比較がupstream個別断言の主な観測対象をカバーすると判断した。
- `TestIssue9979`の`EmptyStmt.Implicit`/position、`TestRangePos`の`Range` position、`TestEmptyFileHasValidStartEnd`の`FileStart`/`FileEnd`はcomplete AST比較に含まれる。`TestIncompleteSelection`と`TestIssue59180`はrecovered AST/error列でも比較される。
- 今回もtest/process toolingだけの変更であり、Gom言語/compiler/stdlibの新しい不足やbugは観測されなかった。core parser logicをGoへ移してはいない。

## 検証

個別検証は次を実行した。

```sh
cd goparser
go test ./internal/upstreamcorpus ./parser -run 'TestRegressionInputs|TestParserOracleUpstreamRegressionCases' -count=1
go test ./cmd/goparser-coverage ./internal/upstreamcorpus
go run ./cmd/goparser-coverage -root .
```

いずれもpassed。coverage出力ではregression input tablesが24/24 exact、全体が281 upstream / 280 exact / 1 skippedになることを確認した。

最終検証はrepo rootで `sh scripts/check-goparser.sh` を実行した。upstream compiler commitは `93f0ddc2ee4cdde8a64daa562f082362c7d2c05e`、runtime pseudo-versionは `v0.0.0-20261206062113-93f0ddc2ee4c` だった。結果は `gom test` 836 run / 0 failed / 1 skipped / warnings 0、`go test ./...` passed。scriptによる追加差分はなかった。
