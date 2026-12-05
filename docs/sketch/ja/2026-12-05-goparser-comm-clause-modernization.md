# goparser select comm clause modernization メモ

2026-12-05。simple statement modernizationに続き、`parse_comm_clause` がsend/receive assignment/receive expressionを直接 `ast.Stmt` へ組み立てていた構造をparser-internal treeへ分けた観測。

## 先に洗った valid / invalid case

既存 valid oracleは次を覆っていた。

```go
package p
func f() { select { case x := <-ch: y(); case ch <- x: z(); default: w() } }
```

```go
package p
func f() { select { case x, ok := <-ch: y(); case <-ch: z() } }
```

less-common invalid oracleは次を覆っていた。

```go
package p
func f() { select { case a, b <- x: } }
```

```go
package p
func f() { select { case a, b, c = <-ch: } }
```

```go
package p
func f() { select { case a, b: } }
```

1件目はsendでLHSが2個、2件目はreceive assignmentでLHSが3個、3件目はreceive expressionでLHSが2個のrecovery。今回はcommがない `case:` も追加した。

```go
package p
func f() { select { case: } }
```

これはexpression自体がmissing operandになる経路で、select case分類へ入る前のerror recoveryもoracle比較する。

## やったこと

- `CommStatement` sum typeを導入し、case commを次に閉じた。
  - `CommSend CommSendData`
  - `CommRecvAssign CommRecvAssignData`
  - `CommRecvExpr CommSingleLhs`
- `ParsedCommClause` は `CommCaseClause` / `CommDefaultClause` に分かれる。defaultの `comm = None` をparser内部状態としては使わず、boundaryでだけ Go-shaped `ast.CommClause.comm = None` へ落とす。
- assignment operatorは `ASSIGN` / `DEFINE` だけなので `CommAssignOp` に閉じた。
- LHS arityもclosed alternativeにした。
  - send/receive expression: `CommSingle` / `CommSingleExcess`
  - receive assignment: `CommAssignOne` / `CommAssignPair` / `CommAssignExcess`
- excess shapeはrecovery後の先頭だけでなく、2個目・3個目・残りを保持する。boundaryではGo parserと同じくsend/expressionは先頭1個、assignmentは先頭2個へ落とす。
- `parse_comm_clause` は `ParsedCommClause` を返し、`parse_select_stmt` が `comm_clause_boundary` でまとめて `ast.StmtCommClause` へ落とす。
- behavior/diagnosticは変えていない。`expected "1 expression"` / `expected "1 or 2 expressions"` は旧実装と同じ位置で、RHSやcolonを読む前に出す。

## 設計のtrade-off

invalid arityをdropせずinternal treeへ残すかどうかが中心だった。Go-shaped ASTへ落ちる時点で余分なexpressionはどうせ消えるため、classification時に捨てる方が簡単だが、それだとinternal treeが「parseされた形状」ではなく「Go AST recovery済みの形状」になる。今回は `CommSingleExcess` / `CommAssignExcess` に余分なexpressionを保持し、truncationをboundaryの責務にした。diagnostic自体はGo parserの順序を変えないためparse中に出している。

`CommRecvExpr` という名前はselect grammar上のreceive expressionを表すが、parserはexpressionの意味検査をしない。実際には `<-ch` 以外のexpressionもここに入り、receiveかどうかの判断はparser層の外に残る。名前だけでsemantic validation済みと読めてしまうのは残っている制限で、`CommExpr` に改名するかは今後の判断余地。

clause bodyは `List ast.Stmt` のまま。select case本体のstatementはsend/receive assignmentやrange/type-switch guardのように後から再解釈されないため、今回のbroad rewrite対象外とした。完全なstatement internal tree化ではここも変わるはずだが、scopeを混ぜないため残した。

`CommSingleExcess` は当初 `CommExtraExprs` recordを入れ子にしていたが、range modernizationの `RangeExcessLhs` と同じく `first/second/rest` を平坦に持つ形へ直した。Gomではnested recordを作れるが、ここでは余分な型名とindirectionが増えるだけで、flat recordの方が読みやすかった。

## `.gomi` とgenerated artifactの観測

今回も internal typeは durable claimで隠した。

```gomi
//gom:private type CommAssignExcessData
//gom:private type CommAssignLhs
//gom:private type CommAssignOp
//gom:private type CommCaseClauseData
//gom:private type CommDefaultClauseData
//gom:private type CommRecvAssignData
//gom:private type CommSendData
//gom:private type CommSingleExcessData
//gom:private type CommSingleLhs
//gom:private type CommStatement
//gom:private type ParsedCommClause
```

signatureが変わったのは `parse_comm_clause` / `parse_comm_clause_list_loop` の2件で、W0005はこの2件だけだった。exact claimをcanonical signatureへ更新して `gom info` はwarningなしになった。新しいhelper functionは再生された `.gomi` 側でexact private claimとして追従した。

`CommAssignOp` を `Option CommAssignOp` で返すため、generated `externs.go` にはその instantiation 用のADT constructor registrationが追加された。手書きinteropを足す必要はなくcompilerが生成したが、internal typeを増やすとruntime metadataも増えることがdiffから見える。これはbugではないが、generated artifact review時のnoiseではある。

generated `parser.go` は `//line` 位置ずれで大きなdiffになった。さらに今回はimplementation commit後に内部recordを平坦化する小さなdesign修正を入れたため、generated artifactの再生成commitが別に必要になった。手でgenerated artifactを直す場面はなかった。

## 観測したGom機能の充足・不足

- 充足: select commを `CommSend` / `CommRecvAssign` / `CommRecvExpr` に閉じられた。`comm_statement_boundary` はexhaustive matchなのでalternative追加時のlowering漏れはcompile errorになる。
- 充足: `CommAssignOp` のような2値operatorをclosed sumにでき、boundaryでだけ `token.ASSIGN` / `token.DEFINE` へ戻せた。
- 充足: `ExprList1` を使うとcase commのLHSが空でないことを型へ入れられた。missing operandでもparserが `BadExpr` を1個作るため、comm分類側でempty list sentinelを扱わなくてよい。
- 充足: excess arityを `first/second/rest` や `first/second/third/rest` のrecordで表せた。空になり得ない「少なくとも2個/3個」は、先頭要素を個別fieldにすることでgenericな nonempty list型がなくても表現できた。
- 摩擦: genericな `List1` がないため、excess表現は用途ごとのrecordになる。ここでは2種類だけなので許容できるが、同じパターンが増えると型名が増える。
- 摩擦: `parse_comm_clause` はまだdiagnosticを出しながらtreeを作る。tree構築をpureにするにはerror recoveryの順序も含めて別層へ移す必要があり、Go oracleを壊さない範囲では残った。

## 検証

- `gom test parser` は 267 run / 0 failed / 1 skipped。
- repo root の `sh scripts/check-goparser.sh` では generated artifact再生成、`gom test ast scanner parser`、`go test ./...` まで通った。全体では 368 run / 0 failed / 1 skipped。

behavior/diagnosticを変える変更は入れていない。validなsend、1個/2個のreceive assignment、receive expression、defaultに加え、excess LHSとempty case commのinvalid recoveryをoracleで確認した。
