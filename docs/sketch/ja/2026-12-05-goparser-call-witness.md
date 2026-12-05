# goparser: call expression witness

## 対象

`parse_call_stmt` は `go` / `defer` の対象expressionを一度 `ast.ExprCall` として組み立てた後、
`expr_call_opt` でGo-shaped ASTをdecodeし直していた。parserがroot callを知っているのに、
その情報を失ってAST type switchへ戻る構造だった。

## behavior preserving refactor

`ParsedExpr` にroot-onlyのcall witnessを追加した。

```gom
type ParsedCall = {
  fun: ast.Expr,
  lparen: token.Pos,
  args: List ast.Expr,
  ellipsis: Option token.Pos,
  rparen: token.Pos,
}
```

`parse_call_or_conversion_annotated` は `ParsedCall` を作り、`call_ptr_boundary` でだけ
`ellipsis = token.NoPos` やslice化を行う。`parse_call_stmt` は `expr_call_opt` を使わず、
root witnessがある場合だけ `ast.GoStmt` / `ast.DeferStmt` を作る。selector、index、binary、
parenthesesなどrootが変わる構築ではwitnessを持たない。

behavior/diagnosticは変えていない。既存oracleにはvalidな `go g(); defer h()` とfunction literal callがあり、
error recovery全体もGo oracleと比較しているため、今回はcase追加なしで397 run / 0 failed / 1 skippedを
維持した。

## 残るgapとwitness設計上の観測

upstreamは次を区別する。

```go
go (g())    // expression in go must not be parenthesized
go x        // expression in go must be function call
```

さらにparenthesized callではerrorを出しつつunparenしたcallを `ast.GoStmt.call` へ入れる。
今回のwitnessはroot-onlyなので、parenthesesでwitnessを消すと「内側がcallだった」ことも分からなくなる。
このgapを直すには、root witnessとは別にunparenthesized call witness、または `CallRoot` /
`CallParenthesized` のようなwitness alternativeが必要そうだ。composite literalのparenthesis witnessと
同じく、単純なroot-only witnessだけではupstreamのunparen依存diagnosticを完全には再現できないことが
分かった。

またupstreamは `BadExpr` ではfunction call errorを再報告しない。今回のrefactorはbehavior preservingなので、
この suppression とmessage本文の差も残っている。

## `.gomi` / generated artifact

`ParsedCall` はdurable private type claimで隠せた。新規helperのexact claimは `gom info parser` が生成し、
警告は出なかった。deadになった `expr_call_opt` は削除した。

## 検証

repo rootで `sh scripts/check-goparser.sh` を実行し、latest `podhmo/gom` mainとの同期、generated Go再生成、
`gom test ast scanner parser`、`go test ./...` まで通った。最終結果は397 run / 0 failed / 1 skipped。
