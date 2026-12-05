# goparser: call expression witness

## 対象

`parse_call_stmt` は `go` / `defer` の対象expressionを一度 `ast.ExprCall` として組み立てた後、
`expr_call_opt` でGo-shaped ASTをdecodeし直していた。parserがroot callを知っているのに、
その情報を失ってAST type switchへ戻る構造だった。

## behavior preserving refactor

`ParsedExpr` にcall witnessを追加した。

```gom
type ParsedCall = {
  fun: ast.Expr,
  lparen: token.Pos,
  args: List ast.Expr,
  ellipsis: Option token.Pos,
  rparen: token.Pos,
}

type CallWitness =
  | CallRoot ParsedCall
  | CallParenthesized ParsedCall
```

`parse_call_or_conversion_annotated` は `ParsedCall` を作り、`call_ptr_boundary` でだけ
`ellipsis = token.NoPos` やslice化を行う。selector、index、binaryなどrootが変わる構築ではwitnessを持たない。
parenthesesでは `CallRoot` を `CallParenthesized` へ変換し、nested parenthesesでは `CallParenthesized` を
そのまま保持する。最初のcommitでは `parse_call_stmt` は `CallRoot` だけをvalid callとして扱い、
behavior/diagnosticを変えなかった。

この過程で、composite literal用に入れていた `composite_paren` は実際にはroot expression全般の
parenthesization witnessだったことが分かった。go/deferでも同じ情報が必要なので、field名を
`parenthesized` へ一般化した。

## behavior fix

upstreamは次を区別する。

```go
go (g())    // expression in go must not be parenthesized。recovered ASTはGoStmt
go x        // expression in go must be function call。recovered ASTはBadStmt
go )        // expected operandだけ。BadExprへfunction call errorを重ねない
```

`CallParenthesized` ではopening parenthesisの位置に `must not be parenthesized` を出し、
unparen後のcallと同じく `ast.GoStmt` / `ast.DeferStmt` を返すようにした。non-callではkeywordを含む
`expression in go/defer must be function call` を出し、BadStmtのend positionもkeyword長に揃えた。
rootが `BadExpr` の場合はupstreamどおりfunction call errorを再報告しない。

oracleには次を追加した。

```go
"package p\nfunc f() { go (g()) }\n"
"package p\nfunc f() { go ((g())) }\n"
"package p\nfunc f() { defer (h()) }\n"
"package p\nfunc f() { go x }\n"
"package p\nfunc f() { defer x }\n"
"package p\nfunc f() { go ) }\n"
"package p\nfunc f() { go (x) }\n"
"package p\nfunc f() { defer ((x)) }\n"
```

結果は405 run / 0 failed / 1 skipped。`parenthesized/non-call expressions in go/defer` の
diagnostic gapは解消した。

## witness設計上の観測

単純なroot-only witnessだけではupstreamのunparen依存diagnosticを再現できない。parenthesesで
witnessを消すのではなく、`CallParenthesized` のように「rootではないがunparenするとこのshape」という
alternativeが必要だった。これはcomposite literalのparenthesis witnessと同じパターンだが、go/deferでは
recovered ASTにもunparen後のcallを入れる必要がある点が異なる。

`BadExpr` suppressionだけは依然としてroot AST shapeを見ている。全expression構築点にbad witnessを
持たせるほどの価値は小さく、error recovery boundaryに近い判断なので今回は残した。

## `.gomi` / generated artifact

`ParsedCall` と `CallWitness` はdurable private type claimで隠せた。新規helperのexact claimは
`gom info parser` が生成し、警告は出なかった。deadになった `expr_call_opt` は削除した。
`Option CallWitness` instantiationに対応するruntime constructor registrationがgenerated `externs.go` に
追加された。

## 検証

repo rootで `sh scripts/check-goparser.sh` を実行し、latest `podhmo/gom` mainとの同期、generated Go再生成、
`gom test ast scanner parser`、`go test ./...` まで通った。最終結果は405 run / 0 failed / 1 skipped。
