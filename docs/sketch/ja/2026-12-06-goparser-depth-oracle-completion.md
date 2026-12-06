# goparser: parse depth oracle completion

2026-12-06

## 結果

upstream `parseDepthTests` 44件すべてをexact generated-input oracleへ移した。各caseについてsmall/big両方で、complete `go/ast` deep equalityとerror position/message列をstdlib `go/parser` と比較する。object resolution depth limitは従来どおりscope外である。

追加順はおおよそ次のとおりである。

1. type constructor: `array`, `slice`, `struct`, `pointer`, `func`, `chan`, `chan2`, `interface`, `map`
2. composite literal: `slicelit`, `arraylit`, `structlit`, `maplit`, `element`
3. primary tail: `dot`, `index`, `slice`, `slice3`, `dottype`, `callseq`, `methseq`
4. unary/binary/call: `binary`, `binaryparen`, `unary`, `addr`, `star`, `recv`, `call`, `conv`
5. statement: `label`, `if`, `ifelse`, `switch`, `typeswitch`, `for0`, `for1`, `for3`, `forrange0`, `forrange1`, `forrange2`, `go`, `defer`, `select`, `block`

`array` は重複カウントに見えるが、上記はcoverage表の系統別分類である。合計は44件である。

## 見つかった問題と再現セット

### 1. nesting bailout後のstatement列が停止しない

再現は `TestParserDepthSwitchOracle/big`、入力formatは次である。

```text
package main; func main() { «switch { default: «» }»}
```

`n = 100001` で展開すると、stdlibは `exceeded max nesting depth` を返す。修正前のgoparserは `parseStmt` が `BailoutNesting` を返した後も、tokenを消費しないまま `parse_stmt_list_loop` が再帰し続けた。この場合parserが戻らないのでoracle CLIもstructural diffも出力できない。`parse_stmt_list_loop` の先頭でbailout状態を見て停止するようにした。

観測: bailoutを例外ではなくexplicit stateとして扱う移植では、upstreamのpanic/recoverによるunwindに相当する停止条件を各反復点へ明示する必要がある。これはGom言語の不足ではなく、制御-flow移植で見落としやすい地点だった。

### 2. unparenthesized function resultでdepth計測が抜ける

再現は `TestParserDepthGoOracle/big`、入力formatは次である。

```text
package main; func main() { «go func() { «» }()» }
```

修正前はerror positionだけがずれ、stdlib `1:600027` に対してgoparser `1:600031` だった。原因はupstream `parseParameters(true)` が結果側で `tryIdentOrType` を無条件に呼ぶのに対し、goparser側はtokenがtype開始に見える場合だけ呼んでいたことである。`{` が来る場合でも `tryIdentOrType` を呼ぶようにそろえた。

観測: nesting depthは「実際にtypeがparseできるか」ではなく「type判定へ入ったか」にも依存する。 upstreamのpanic/recoverをexplicit stateへ直すだけでなく、失敗する探索の呼び出し有無もobservableだった。

### 3. nested channel typeのAST loweringが非線形になる

再現は `TestParserDepthChanOracle` と `TestParserDepthChan2Oracle` である。入力formatは次である。

```text
package main; var x «chan »int
package main; var x «<-chan »int
```

修正前はnested channel treeを各段でboundaryからlowerし直し、深い入力でほぼ終わらない/高CPUになった。`ParsedChanType` treeへ既にlower済みのinner ASTを入れて、外側nodeを1回ずつ作るようにした。

観測: Gom側の代数的な中間表現へ一度落とす設計自体は使えたが、Go ASTへの変換をboundaryで繰り返すと深い再帰入力で計算量が変わる。core logicは `.gom` のまま線形化できた。

### 4. 深い一致ASTで `reflect.DeepEqual` がstack overflowする

再現は修正前の `TestParserDepthInterfaceOracle/small` である。入力formatは次である。

```text
package main; var x «interface { M() «int» }»
```

`n = 99991` ではgom/stdlib両方のparseは完了したが、oracle comparisonの `reflect.DeepEqual` がrecursiveにASTをたどり、Go runtimeのgoroutine stack limitでfatal errorになった。不一致でもなければdiffでもなく、test process自体が落ちる。

対応として `internal/oraclediff.Diff` の一致fast pathを反復的なexplicit-stack equalityへ変えた。不一致時だけ従来どおりbounded `cmp.Diff` を使う。`ast.Object` / `ast.Scope` は従来のcmp optionと同じく無視し、nil sliceとempty sliceの違いは保持する。

観測: 深いAST比較では `cmp.Diff` のperformanceだけでなく、標準libraryの `reflect.DeepEqual` 自体もprocess限界だった。「一致時は速い」というfast pathも深さに対して安全でなければoracleとして使えない。

## うまくいった部分

- 上記以外のcaseでは、追加したexact oracleがparse behavior修正なしでsmall/bigとも一致した。
- upstreamの `«»` format展開、parseMultiplier、small/big境界はGo test helper側で再現できた。core parser logicをGoへ移す必要はなかった。
- 1caseずつ追加する運用で、失敗が出たcaseと無関係なcaseを切り分けられた。
- `runParserDepthOracle` helperへsmall/big実行を寄せた後は、各case追加はformatと係数だけの小さいcommitになった。

## 残っているprocess限界

- deep ASTが不一致だった場合は、現在も `cmp.Diff` 側が深い再帰や大きなdiff生成で重くなる可能性がある。今回は最終的に全case一致したため、この経路はcoverage完了のblockingにはならなかった。
- big入力では1caseあたり100万byte級入力、10万node級ASTになり得る。全件を routine に回すとtest時間は無視できないため、今後 coverage を増やす場合も代表caseと全件実行を分けるべきである。
