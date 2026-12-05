# goparser: empty index recoveryをupstreamへ揃えた記録

2026-12-06

## 対象

upstream Go parser testdataのerror recovery corpusを確認したところ、`issue44504.src` 相当の空indexだけがずれていた。

最小再現:

```go
package p
func f() { var items []bool; items[] = false }
```

Go parserは `]` の位置で1件だけ diagnosticを出し、zero-widthな `BadExpr` をindexへ持つ `IndexExpr` としてrecoverする。

```text
2:36: expected operand, found ']'
```

修正前のgoparserは空index専用経路を持たず、通常の `parse_rhs` へ進んでいた。このため `]` をoperand errorとして読んだあと、closing bracket / block / EOFへ進む過程で後続errorがcascadeし、recovered ASTもGo oracleとずれていた。GOROOTの `issue44504.src` 全体では、修正前は次のような追加errorが出ていた。

```text
expected ';', found 'EOF'
expected ';', found 'EOF'
expected ']', found 'EOF'
expected '}', found 'EOF'
```

## 修正

upstream `parseIndexOrSliceOrInstance` と同じく、`[` 直後が `]` なら専用 recoveryへ入るようにした。

- `]` の位置へ `expected operand` diagnosticを出す
- `]` をconsumeする
- `BadExpr{from: rbrack, to: rbrack}` をindexへ持つ `IndexExpr` を返す

parser-internal representationは増やしていない。upstreamがAST上も `IndexExpr` + zero-width `BadExpr` という形を要求するので、ここではGo-shaped ASTを直接作るのが正しい。

## oracle

最小再現を `TestParserLessCommonErrorRecovery` に追加した。あわせて、GOROOT `go/parser/testdata` の `.src` error corpus 7件を `TestParserOracleUpstreamErrorCorpus` として追加した。

- `commas.src`
- `issue11377.src`
- `issue23434.src`
- `issue3106.src`
- `issue34946.src`
- `issue44504.src`
- `issue64534.src`

これらは upstream error testと同じく `DeclarationErrors | AllErrors` で、recovered ASTとerror position/message列を比較する。修正後は7件すべて一致した。

## 観測

- 今回もGom言語側の不足は出なかった。upstreamの専用recoveryをそのまま写すだけで、既存のerror suppressionとstatement recoveryに自然に乗った。
- 関数signatureは変わらず、`.gomi` のexact private claim更新は不要だった。
- 最初に入れた形はnested `if`のbrace不足で `gom check` が多数のE0101を出した。これはGomのnewline ruleというより、深いnested `if`を1行形へ増やしたことによる編集ミスである。`gom fmt`後は通常のblock形になり読みやすい。
- generated `parser.go` は再びline shiftで大きな差分になった。これはbehavior diff自体よりgenerated artifactのreview noiseが大きいことを示している。

## 検証

repo rootで次を実行し、478 run / 0 failed / 1 skipped / warnings 0、`go test ./...` passed。

```sh
GOM_BIN=/tmp/gom-main-343144db GOM_MODULE_REF=343144dbe6a669201b63f758d6be46166228085a sh scripts/check-goparser.sh
```
