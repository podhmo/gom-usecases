# goparser: generic declaration modernization

## 対象

`parse_gen_import` / `parse_gen_value` / `parse_gen_type` は、parenthesized declaration groupと
single specの2形態をそれぞれ直接 `ast.GenDecl` へ組み立てていた。single spec側ではsourceにない
parenthesesを表すため `lparen = token.NoPos` / `rparen = token.NoPos` を作り、同じboundary表現が3箇所に
重複していた。

## behavior preserving refactor

parser-internal shapeを導入した。

```gom
type GenDeclGroupData = { lparen: token.Pos, specs: List ast.Spec, rparen: token.Pos }

type GenDeclShape =
  | GenDeclGroup GenDeclGroupData
  | GenDeclSingle ast.Spec

type ParsedGenDecl = {
  doc: Ptr ast.CommentGroup,
  tok_pos: token.Pos,
  tok: token.Token,
  shape: GenDeclShape,
}
```

`gen_decl_boundary` でだけ `ast.GenDecl` を作る。single specの `NoPos` parenthesesと1要素slice化は
boundaryへ集約した。behavior/diagnosticは変えていない。import/value/typeそれぞれspec parsingは異なるが、
group-vs-singleの構造は同じなので、specそのものではなくparenthesized shapeだけを共通化する形にとどめた。

oracleは既存coverageでsingle/group import、const/var group、type group、commentsを広く比較済みなので、
今回はcase追加なしで十分と判断した。結果は397 run / 0 failed / 1 skippedのまま。

## 観測

この種のshared shapeは小さいsum typeで十分だった。一方でspec parsing自体はkeywordごとの意味論が強く、
無理にgeneric化すると関数値やtype parameter化が必要になる。Gomでもshape共有と意味論分離を分けることで、
簡単な重複除去にとどめやすい。

`.gomi` では `GenDeclGroupData` / `GenDeclShape` / `ParsedGenDecl` をdurable private type claimで隠せた。
新規helperのexact private claimは `gom info parser` が生成し、警告は出なかった。

## 検証

repo rootで `sh scripts/check-goparser.sh` を実行し、latest `podhmo/gom` mainとの同期、generated Go再生成、
`gom test ast scanner parser`、`go test ./...` まで通った。最終結果は397 run / 0 failed / 1 skipped。
