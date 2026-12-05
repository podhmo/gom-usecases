# goparser: function declaration の parser-internal tree 化

## 対象

`parse_func_decl` は receiver、type parameters、body をそれぞれ nil `FieldList` /
nil `BlockStmt` で扱っていた。さらに type parameters の有無に関わらず、まず
`parse_func_type_after_keyword` で `type_params = nil` の `ast.FuncType` を作り、
type parameters がある場合だけ record copyで差し替えていた。

これはGo ASTの形に早く寄せすぎた内部表現で、function declarationの構文上の
optional partsを内部的には区別できない。

## 変更

`ParsedFuncDecl` を導入し、receiver / type parameters / body を `Option` で保持する。

```gom
type ParsedFuncDecl = {
  doc: Ptr ast.CommentGroup,
  func_pos: token.Pos,
  recv: Option (Ptr ast.FieldList),
  name: Ptr ast.Ident,
  type_params: Option (Ptr ast.FieldList),
  params: Ptr ast.FieldList,
  results: Ptr ast.FieldList,
  body: Option (Ptr ast.BlockStmt),
}
```

`parse_func_decl` は parameter listとresult listを直接parseしてこのtreeを返す。
`func_decl_boundary` だけが nil receiver / nil type parameters / nil body を作り、
`ast.FuncType` と `ast.FuncDecl` を組み立てる。`parse_decl` はboundary経由で従来の
`ast.Decl` を得る。

最初のcommitではbehaviorとdiagnosticを変えていない。oracle caseは追加しなかった。
既存coverageに bodyless declaration、通常関数、method receiver、多結果、generic
function/type、function literalがある。

## 観測

- `parse_func_type_after_keyword` を経由せずdeclaration側でparams/resultsを組み立てる
  だけで、`nil type_params`の仮 `FuncType` とcopyが消えた。ここはtree化の効果が
  分かりやすい。
- `.gomi` では今回、accidental public declarationを生成する前に
  `//gom:private type ParsedFuncDecl` と更新後のexact `parse_func_decl` claimを入れた。
  そのため前回struct fieldで踏んだ「public declarationが優先されてprivate claimが落ちる」
  問題は起きなかった。operation orderが重要。
- `Option (Ptr ast.BlockStmt)` の新しいインスタンス化で generated `externs.go` に
  `rt.RegisterADTConstructors` blockが増えた。struct fieldの`Option (Ptr ast.BasicLit)`と同じ
  generated artifact noiseである。
- 変更がファイル末尾寄りだったためか、generated `parser.go` diffは前回ほど巨大ではないが、
  それでも `//line` shift中心の差分が出る。

## 検証

repo rootで `sh scripts/check-goparser.sh` を実行し、latest `podhmo/gom` mainとの同期、
`gom fmt`、generated Go再生成、`gom test ast scanner parser`、`go test ./...` まで通った。
結果は377 run / 0 failed / 1 skipped。
