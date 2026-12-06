# goparser: upstream corpus coverage auditor prototype

2026-12-06

## 目的と範囲

`podhmo/gom#647` の残りprocess改善の先頭として、upstream corpus coverageを機械的に集計する最小prototypeを追加した。対象は完璧な全upstream追跡ではなく、次回auditがそのまま使えるcoverage表とmachine-readable reportである。

今回のprototypeが数えるのは、機械的に列挙またはbyte-identicalな対応付けができる次の5系統だけである。

1. `go/parser/short_test.go` の `valids` / `invalids`
2. `go/parser/testdata/*.go2`
3. `go/parser/testdata/*.src`
4. `go/parser/parser_test.go` の `parseDepthTests`
5. `go/ast` / `go/parser` / `go/scanner` / `go/token` 配下のnon-test `.go` files（100KiB以下）

`parser_test.go` 由来の手動転写regression cases、object resolution、resolver、`ParseDir`、`Trace`、FileSet internalsは今回のexact coverage判定に入れない。manual regression casesは有益なcoverageだが、upstream itemとのbyte-identical対応が機械的に保証されないためexactには数えない。

## exact coverageの判定ルール

今回は小さく、次の条件を両方満たすものだけをexact coverageと数える。

1. upstream itemがtest実行時に機械的に列挙されるか、repo側のtest source内でbyte-identicalなfilename/formatとして対応付けできる
2. oracle比較がcomplete `go/ast` structural equalityを含み、error corpusやinvalid inputではerror position/message列もexactに比較している

補足条件は次のとおりである。

- real Go filesではvalid fileだけをexactとし、stdlib自身がparse errorを返すfileはintentional exclusionとして数える
- parse-depthはupstream format文字列がbyte-identicalで、small/big両方のgenerated inputを比較する場合だけexactとする。resolver scope depthは従来どおりscope外である
- auditorはcoverage構造のauditであり、testが現在passするかどうかの代替ではない。pass/failは従来どおり `gom test` / `go test` で確認する

## 追加したprototype

`goparser/cmd/goparser-coverage` を追加した。process toolingなのでGoで書いている。

```sh
cd goparser
go run ./cmd/goparser-coverage -root .
go run ./cmd/goparser-coverage -root . -format json
```

markdown表またはJSONをstdoutへ出す。`-format json` には `go_version`、`goroot`、categoryごとの `total` / `exact` / `missing` / `extra` / `excluded` / evidenceが入る。

実装はGo ASTを使って次を読む。

- upstream `short_test.go` の `valids` / `invalids` 件数
- upstream `parser_test.go` の `parseDepthTests` format
- repo側 `runParserDepthOracle` のformat literal
- repo側 `.src` error corpus filename list

あわせて、dynamic extractionや `requireOracleMatch` などcoverageをexactとみなす根拠になるtest構造がrepo sourceへ残っているかを文字列evidenceとして確認する。このevidence確認は軽いprototypeであり、test logic全体の形式的証明ではない。

## 初回集計結果

実行環境は `go1.27.1`、GOROOTは `/usr/local/go` だった。

| corpus | upstream | exact | skipped | missing | extra | rule |
| --- | ---: | ---: | ---: | ---: | ---: | --- |
| short_test.go valids/invalids | 166 | 166 | 0 | 0 | 0 | upstream arraysをtest時に機械抽出し、complete AST + exact errorsを比較 |
| testdata/*.go2 | 15 | 15 | 0 | 0 | 0 | upstream `.go2` をdynamic enumerationし、complete AST + exact errorsを比較 |
| testdata/*.src error corpus | 7 | 7 | 0 | 0 | 0 | repo testがfilenameをbyte-identicalに列挙し、complete recovered AST + exact errorsを比較 |
| parser_test.go parseDepthTests | 44 | 44 | 0 | 0 | 0 | upstream formatがbyte-identicalで、small/big generated inputsをcomplete AST + exact errorsで比較 |
| real files in go/ast, go/parser, go/scanner, go/token | 25 | 24 | 1 | 0 | 0 | valid fileをdynamic enumerationしてcomplete ASTを比較。invalid fixtureは除外 |
| **total** | **257** | **256** | **1** |  |  |  |

内訳は `short_test.go` がvalid 100 / invalid 66、real filesがvalid 24 / invalid-or-unparseable 1だった。除外された1件は `src/go/parser/testdata/issue42951/not_a_file.go/invalid.go` であり、stdlib parseでもerrorになるためexisting testのdynamic skipと同じ扱いである。

## 観測

- 既存coverageは今回の狭いexactルールでも欠けが少なかった。機械列挙可能な257項目中256項目がexact、1項目はintentional exclusionだった。
- `.src` corpusだけはrepo側filename listがhardcodedだが、現行GOROOTの7件と完全一致していた。今後upstreamへ `.src` が増えた場合はmissingとして検出できる。
- parse-depth coverageは44件のformatがすべてbyte-identicalだった。upstreamでformatが追加・変更された場合はmissing/extraとして出る。
- short_testと`.go2`はdynamic extraction/enumerationなので、upstream件数が変わってもauditor上はautomaticに追従する。ただしtest harness自体が壊れた場合のpass/fail確認は別途必要である。
- manual regression casesは現状exact分母へ入らない。今後さらに厳密に追うなら、upstream inputとのbyte-identical対応表か機械抽出へ移す必要があるが、今回のprototype scopeには入れなかった。
- evidenceはsource内の構造的な目印を見るだけなので、`requireOracleMatch` の行がrenameやformatで見えなくなると保守的にexactが落ちる。これは過大計測よりよい一方、将来のupstream sync checkerとは別にevidenceを安定化する余地がある。

## Gom言語/compiler/stdlibへの観測

今回はprocess toolingだけを追加し、core scanner/parser/ast logicには触れていない。そのため新しいGom言語機能不足やcompiler bugは観測されなかった。coverage audit自体はGoで書ける範囲であり、Gom移植の核心をGoへ移す判断はしていない。

## 検証

個別検証は次を実行した。

```sh
cd goparser
go test ./cmd/goparser-coverage
go run ./cmd/goparser-coverage -root .
go run ./cmd/goparser-coverage -root . -format json
```

`go test ./cmd/goparser-coverage` はpassed。markdown出力では上記表、JSON出力では同じ内容がmachine-readableに出ることを確認した。

最終検証はrepo rootで `sh scripts/check-goparser.sh` を実行した。upstream compiler commitは `15957dda784860a1f712d38cbc0359da10bff123`、runtime pseudo-versionは `v0.0.0-20261205210035-15957dda7848` だった。結果は `gom test` 836 run / 0 failed / 1 skipped / warnings 0、`go test ./...` passed。scriptによる追加差分はなかった。
