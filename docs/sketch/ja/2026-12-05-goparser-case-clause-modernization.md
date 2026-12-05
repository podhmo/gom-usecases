# goparser switch case clause modernization メモ

2026-12-05。select comm clause / control-flow guard modernizationに続き、switch case clauseのdefaultをempty expression listで表していた構造をparser-internal sum typeへ分けた観測。

## 先に洗った valid / invalid case

既存 valid oracleはexpression switchとtype switchの `case x:`、複数expression、defaultを覆っていた。select側ではempty `case:` を追加済みだったが、switch側の同じrecoveryは未カバーだったため追加した。

```go
package p
func f() { switch x { case: } }
```

この入力ではcase expression自体がmissing operandとなり、parserは `BadExpr` を1個持つcase expression listとしてrecoverする。empty listにはならない点が重要で、valid parseでもinvalid recoveryでもempty listはdefaultだけを意味していた。

## やったこと

- `ParsedCaseClause` sum typeを導入し、次に閉じた。
  - `ParsedCaseExpressions CaseExpressionClauseData`
  - `ParsedCaseDefault CaseDefaultClauseData`
- case expression listは `ExprList1` で保持する。missing operandでもparserが `BadExpr` を1個作るため、nonempty invariantが成立する。
- `parse_case_clause` は `ast.StmtCaseClause` ではなく `ParsedCaseClause` を返す。
- `parse_switch_stmt` が `case_clause_boundary` でまとめてGo-shaped `ast.CaseClause` へ落とす。defaultのempty `list` はこのboundaryでだけ作る。
- behavior/diagnosticは変えていない。

## 設計のtrade-off

一見すると `list: Option ExprList1` でも足りるが、Go grammarでは `case ExpressionList` と `default` は別alternativeである。単にexpression listがないcaseなのではなく、keyword自体が違う。`case` positionだけを保持するrecordに `Option` を足すと、positionからkeywordを推測する必要が残る。sum typeにするとcase/defaultのどちらをparseしたかがそのまま型になる。

clause bodyは引き続き `List ast.Stmt` であり、statement本体のinternal tree化は今回のscope外。case/default分岐の再解釈はないため、ここで無理にstatement treeへ広げなかった。

今回の変更はこれまでのrange/simple/comm/guard modernizationより小さい。ただし、「empty listはdefaultを意味する」というimplicit sentinelが残っている最後のclause系入口だったため、select comm clauseと同じ形へ揃える意味はあった。

## `.gomi` とgenerated artifactの観測

新しいinternal typeは durable claimで隠した。

```gomi
//gom:private type CaseDefaultClauseData
//gom:private type CaseExpressionClauseData
//gom:private type ParsedCaseClause
```

signatureが変わったexact private claimは `parse_case_clause` / `parse_case_clause_list_loop` の2件で、W0005もこの2件だけだった。canonical signatureへ更新して `gom info` はwarningなしになった。

generated `parser.go` は `//line` 位置ずれで数千行のdiffになった。実装差分は `.gom` で60行程度なので、review時のnoiseは変わらない。手書きgenerated Goへの介入はなかった。

## 観測したGom機能の充足・不足

- 充足: case/defaultを2 constructorのsum typeで表し、boundaryの `match` をexhaustiveにできた。
- 充足: `ExprList1` をそのまま使えた。empty caseでも `BadExpr` による1要素listになるため、特別なempty fallbackは要らなかった。
- 充足: `parse_select_stmt` のcomm clause boundaryと同じく、`List.map case_clause_boundary` でclause list全体を一度にloweringできた。pipelineとpartial applicationで短く書けた。
- 摩擦: 小さな内部treeでもrecord typeとboundary関数が増える。今回はdomain alternativeが明確なので釣り合うが、同じ粒度のclause系が増えるとboilerplateが目立つ。sum constructorにinline recordを直接書けるなら多少減らせるかもしれないが、現状はpayload recordを別名で定義する書き方に統一した。

## 検証

- `gom test parser` は 271 run / 0 failed / 1 skipped。
- repo root の `sh scripts/check-goparser.sh` では generated artifact再生成、`gom test ast scanner parser`、`go test ./...` まで通った。全体では 372 run / 0 failed / 1 skipped。

behavior/diagnosticを変える変更は入れていない。validなcase expression list/defaultに加え、empty switch caseのinvalid recoveryをGo oracleと比較した。
