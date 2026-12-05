# goparser: if header の missing condition を parser-internal shape 化した記録

2026-12-05

## 対象

`parse_if_header` は parsing 中に `BadExpr` を作り、`(Option ast.Stmt, ast.Expr)` を返していた。initializer / condition の simple statement は既に parser-internal tree だったが、missing condition だけが Go-shaped error nodeへ早く落ちていた。

今回は `IfHeaderShape` を追加した。

- `IfHeaderMissingCondition token.Pos`
- `IfHeaderRegular IfHeaderParts`

`IfHeaderParts` は従来どおり init、condition candidate、semicolon spellingを保持する。`BadExpr` は `if_header_boundary` でだけ作る。`parse_if_stmt_body` は boundary済みの init/conditionを受け取り、従来どおり `ast.IfStmt` を組み立てる。

## 挙動

挙動と diagnostic は変えていない。既存oracleには少なくとも次がある。

- `if { }`
- `if x; { }`

`gom test parser` は 345 run / 0 failed / 1 skipped、`go test ./parser` も通った。

## `.gomi` 観測

`parse_if_header` の返り値を変えたため、exact private claimは当然 stale になった。今回は `gom info` が次の W0005 を出した。

```text
stale private claim for `parse_if_header` — the implementation declaration changed,
so the member returned to the draft public surface
```

これは期待どおりの warningである。修理手順は次の3点だった。

1. `//gom:private fn parse_if_header ... -> IfHeaderShape` に exact claimを更新する
2. durable `//gom:private type IfHeaderShape` を追加する
3. 生成済みの public `type IfHeaderShape` / `fn parse_if_header` blockを消して `gom info` を再実行する

`EmbeddedTypeRoot` のときと違い、`IfHeaderShape` は private typeをconstructor引数に持たないため、生成 `.gomi` 自体が E0201 になる事故は起きなかった。warning drivenで修理できる通常ケースと、参照closureによって破壊的な `.gomi` が生成されるケースは分けて考える必要がある。

## 観測

if headerのmissing conditionは、parser内部では「conditionがない」という回復状態だが、Go ASTでは `BadExpr` としてしか表れない。この種のerror nodeをparser状態として使わずboundaryへ移す整理は、sum type化の対象として小さいが分かりやすい。

一方で、diagnostic自体は parsing 順序に依存する。今回も `missing condition` / `unexpected newline` の error emissionは boundary関数側に残した。Gomの型でsyntax shapeを閉じても、Go parser-compatibleなerror recoveryでは「構造のboundary」と「diagnostic emissionのタイミング」は完全には分離できない。
