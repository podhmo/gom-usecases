# goparser simple statement modernization メモ

2026-12-05。type assertion modernization に続き、`parse_simple_nonassign` が label/send/incdec/expression を直接 `ast.Stmt` へ落としていた構造を parser-internal tree へ分けた観測。

## 先に洗った valid / invalid case

既存 valid oracle は次を覆っていた。

- expression statement / assignment / compound assignment: `x++; x--; ch <- x; x += 1`
- valid label: `L: x(); goto L`
- send は select case 側でも `case ch <- x` として覆われている

label の invalid path は未カバーだったため、less-common oracle に2件追加した。

```go
package p
func f() { 1: x() }
```

```go
package p
func f() { if x: x() { } }
```

1件目は identifier でない expression の label、2件目は label を許さない simple statement contextでの label。どちらも Go parser と同じく `illegal label declaration` 系のdiagnosticと recovered ASTを比較する。複数 expression の `x, y++` は既存 invalid oracleが覆っている。

## やったこと

- `SimpleStatement` sum typeを導入し、次をclosed alternativeにした。
  - `SimpleExpression ast.Expr`
  - `SimpleAssignment SimpleAssignmentData`
  - `SimpleSend SimpleSendData`
  - `SimpleIncDec SimpleIncDecData`
  - `SimpleLabeled SimpleLabelData`
  - `SimpleBadLabel SimpleBadLabelData`
- `SimpleAssignmentData` は LHS/RHS両方を `ExprList1` で持つ。assignmentは少なくとも1 expressionずつなので、空listを作れない。
- `parse_simple_nonassign` は `ast.Stmt` ではなく `SimpleStatement` を返す。
- `parse_plain_assign_rhs` も `SimpleStatement` を返し、assignmentだけを特別扱いしないようにした。
- `simple_statement_boundary` だけが `SimpleStatement` を Go-shaped `ast.Stmt` へ落とす。`SimpleBadLabel` の `ast.BadStmt` もここで作る。
- `RangeOrSimple` と `SwitchPlainStmt` は `ast.Stmt` ではなく `SimpleStatement` を保持する。range clauseやtype-switch guardへ再解釈する間は Go-shaped statementへ落ちない。
- behavior/diagnosticは変えていない。illegal labelの `add_error` はこれまでどおり parse時点で出し、recovered shapeだけを `SimpleBadLabel` として運ぶ。

## 設計のtrade-off

`SimpleStatement` という名前には違和感が残る。Go grammar上の labeled statementは simple statementではないが、Go parserの `parseSimpleStmt(labelOk)` に合わせた実装では labelがこの入口に入る。今回のtreeは「simple statement grammarだけ」のtreeではなく、「parserがsimple statement startから分岐するstatement形状」のtreeになっている。名前を変えるなら `SimpleOrLabeledStatement` 寄りだが、既存の `SimpleStmtMode` / `parse_simple_nonassign` との対応を優先して `SimpleStatement` にした。

`SimpleBadLabel` は invalid shapeをdomain alternativeとして表せたが、diagnostic自体は boundary conversionではなく parse中に出している。完全にpureなtree構築へ寄せるなら errorもtree validation側へ移せるが、Go parserの同期・位置挙動を変えない今回の範囲では parse時点 emissionを残した。

assignment operatorは `token.Token` のまま。range clauseでは `DEFINE` / `ASSIGN` だけが有効なので closed `RangeAssignOp` にしていたが、ordinary assignmentでは `ADD_ASSIGN` など全 assignment operatorが有効であり、別sum typeを作っても機械的な写しになるだけだった。ここではtoken enumをdomain値として使うことを許容した。

`SimpleAssignmentData` が持つ `ExprList1` は type assertion modernizationで導入した `ParsedExpr` ベースのまま。そのためassignment treeの中にもroot type assertion witnessが残り得る。boundaryでは `expr_list1_to_list` が常に `ast.Expr` へ落とすので外部には出ないが、simple statement treeだけを見ると必要以上の情報を持つ。これはexpression layer全体をinternal tree化するまでは避けにくい結合だった。

## `.gomi` 追従で起きたこと

internal typeは durable claimで隠した。

```gomi
//gom:private type SimpleAssignmentData
//gom:private type SimpleBadLabelData
//gom:private type SimpleIncDecData
//gom:private type SimpleLabelData
//gom:private type SimpleSendData
//gom:private type SimpleStatement
```

signatureが変わったのは `parse_plain_assign_rhs` と `parse_simple_nonassign` の2件で、`gom info` は両方にW0005を出した。前回のtype assertion modernizationでは11件だったので、今回のdriftは小さい。対応は同じく exact private claimのcanonical signature更新。`fn` / `let` にname-only durable claimがない摩擦は変わらないが、大規模renameでなければ更新コストは限定的だった。

## 観測したGom機能の充足・不足

- 充足: label/send/incdec/expression/assignment/invalid labelを1つのsum typeへ閉じ込められた。`simple_statement_boundary` の `match` がexhaustiveなので、新しいalternativeを足したときにboundary更新漏れはcompile errorになる。
- 充足: `ExprList1` をassignmentのLHS/RHSに使い回せた。type assertion witnessを運ぶ必要があるswitchと、nonempty invariantを使いたいassignmentの両方に同じ形が乗った。
- 充足: `RangeOrSimple` と `SwitchPlainStmt` のpayloadを差し替えるだけで、range/type-switchへの再解釈経路へinternal treeを載せられた。statementをfake decodeする必要はなかった。
- 摩擦: `send` がGomのreserved wordなので、boundary内の binder名を `send_stmt` に変える必要があった。Go parserの用語をそのまま写せない小さな衝突だった。
- 摩擦: multiline applicationのnewline規則で、`assign_stmt` の引数をそのまま次行へ並べるとparse errorになった。全体をparenthesizeする必要がある。guideどおりの規則だが、長いboundary conversionでは最初に躓きやすい。
- 摩擦: generated `.go` は `//line` のずれで大きなdiffになる。今回も101行程度の `.gom` diffに対し、generated diffは数千行になった。正しさには影響しないが、stacked PR reviewではnoiseになる。

## 検証

- 実装時点の `gom test parser` は 264 run / 0 failed / 1 skipped を維持した。
- invalid label oracle追加後は `gom test parser` が 266 run / 0 failed / 1 skipped。
- repo root の `sh scripts/check-goparser.sh` では generated artifact再生成、`gom test ast scanner parser`、`go test ./...` まで通った。全体では 367 run / 0 failed / 1 skipped。

behavior/diagnosticを変える変更は入れていない。`x, y++` の複数expression diagnostic、合法label、非ident label、label不可context、send/incdec/expression/assignmentの既存oracleを維持した。
