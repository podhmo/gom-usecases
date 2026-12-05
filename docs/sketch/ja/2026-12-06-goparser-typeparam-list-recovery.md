# goparser: type parameter listのmissing comma recovery

2026-12-06

## 対象

`type T [x = y]int` の recovery gapを埋めた。これは RHS context の問題ではなく、type specの `[` が array typeとtype parameter listの ambiguityへ入ったあとの parameter-list recovery の問題だった。

upstream Go parserではこの入力は type parameter list側へ進み、recovered AST は type parameter list内に type-only field `x` と `y` を持つ。default modeの diagnostic は同じ行の後続error suppressionにより1件だけになる。

```text
2:11 missing ',' in parameter list
```

`AllErrors` では closing `]` の位置にもう1件出る。

```text
2:11 missing ',' in parameter list
2:14 missing type constraint
```

## 原因

goparser側の `parse_param_parts_after_first_loop` は、type spec ambiguityで最初のtype parameter候補を既に読んだあとの残りをparseする loopだった。通常の `parse_param_parts_loop` は upstream `parseParameterList` と同じく `at_comma` を使っていたが、after-first loopだけが実際の `token.COMMA` があるかを直接見ていた。

そのため `x = y` では、`x` を読んだあとの `=` を「inserted commaとしてrecoverできる missing comma」ではなく loop終端とみなしていた。結果として upstream が `y` を2番目のparameter候補として読むところへ進めず、recovered ASTとdiagnosticがずれていた。

## 修正

after-first loopも `at_comma p "parameter list" closing` を使うようにした。`at_comma` は upstreamと同じく、closingでもEOFでもないtokenを見たときに missing comma diagnosticを出し、commaがinsertedされたものとして parsingを続ける。直後の `next` がそのtokenをconsumeするため、`=` のあとの `y` が次のparameter候補として読まれる。

parser-internal representationは追加していない。`ParamPart` / `params_to_fields` / same-line suppressionの既存構造でupstreamに一致した。

## oracle

次を追加した。

valid control:

```go
package p
type T [x, y any] int
```

```go
package p
type T [x any, y any] int
```

invalid regression:

```go
package p
type T [x = y]int
```

invalid regressionはdefault modeで recovered AST / diagnostic position / diagnostic textを比較し、さらに `AllErrors` でも `missing type constraint` まで比較する。

実装前は追加した invalid caseが recovered AST mismatchで失敗することを確認した。実装後は個別確認と full checkが通った。

## 周辺確認

upstream heuristicの周辺として、次の形も一時的なmatrix testで stdlib oracleと比較した。いずれも recovered AST / error列が一致した。

```text
type T [x = y]int
type T [x == y]int
type T [x + y]int
type T [x * y]int
type T [x * []int]int
type T [x *[]int]int
type T [x []int]int
type T [x, y any]int
type T [x any y any]int
type T [x = y any]int
type T [x | y]int
type T [x ~int]int
type T [x (int)]int
type T [x ([]int)]int
type T [x *int,]int
type T [x,]int
type T [x any,]int
type T [x
]int
```

このmatrix自体は広域rewriteの根拠ではなく、今回の1箇所の修正で観測したgapが閉じたことの sanity checkである。永続oracleには最小のvalid controlとregressionだけを残した。

## 観測

- Gom言語側の不足は出なかった。`at_comma` という既存helperをafter-first loopでも使うだけで、diagnosticとASTの両方が一致した。
- 関数signatureは変わらなかったため `.gomi` の exact private claim更新は不要だった。今回のような局所behavior fixでは、durable private type claimとexact private claimの運用コストは出なかった。
- generated `parser.go` は1行削除による `.gom` line shiftで大きな差分になった。upstream `343144db` の line-layout fingerprintはbuild cache invalidationを改善するものであり、committed generated artifactのreview diff自体を小さくするものではない。

## 検証

repo rootで次を実行し、469 run / 0 failed / 1 skipped / warnings 0、`go test ./...` passed。

```sh
GOM_BIN=/tmp/gom-main-343144db GOM_MODULE_REF=343144dbe6a669201b63f758d6be46166228085a sh scripts/check-goparser.sh
```
