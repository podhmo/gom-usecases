# goparser: label statementのsemicolon判定

## 対象

`parse_stmt` はsimple statementを一度 `ast.Stmt` へ落とし、`stmt_is_labeled` で
`ast.StmtLabeled` かをdecodeしていた。しかし直前に `parse_simple_stmt_mode_tree` が
`SimpleStatement` treeを返すため、labelかどうかはASTを作る前に分かる。

## behavior preserving refactor

`parse_stmt` のsimple statement分岐で `SimpleStatement` treeを保持し、
`SimpleLabeled` かどうかで `expect_semi` を分けるようにした。ASTへのloweringは
分岐後に1回だけ行う。

```gom
let stmt = parse_simple_stmt_mode_tree p SimpleLabelOk
match stmt {
  SimpleLabeled _ -> ()
  _ -> ignore expect_semi p
}
simple_statement_boundary stmt
```

deadになった `parse_simple_stmt_mode`、`parse_simple_stmt`、`stmt_is_labeled` を削除した。
behavior/diagnosticは変えていない。既存oracleにはvalid labelとillegal label declarationの
coverageがあるため、今回の追加caseはなし。結果は422 run / 0 failed / 1 skippedのまま。

## 観測

この箇所はtree化済みの領域にAST boundaryを1つ残しているだけだった。内部treeをconsumerへ
そのまま渡せばdecode helperを丸ごと消せるため、大きなwitness追加よりも簡単で効果が大きい。

作業中にcontiguousなhelper blockを削除しすぎて `parse_range_or_simple` まで消したが、
`gom check` がundefined nameを即座に出し、HEADから該当関数だけ復元して修正できた。
`.gomi`でもdead helperのexact private claimを消すだけでwarningなく生成できた。
