# goparser: composite literal head witness

## 対象

`composite_lit_suffix_ok` は `{` の前の式が composite literal typeになり得るかを、
`parser_unparen` で括弧を剥がしてから Go-shaped `ast.Expr` を type switchで判定していた。
これはparserが自分で作った式のroot shapeを失い、後からAST decodeし直す構造だった。

## behavior preserving refactor

`ParsedExpr` に `CompositeLitHead` witnessを持たせた。

```gom
type CompositeLitHead =
  | CompositeHeadConditional // Bad/Ident/Selector/Index/IndexList。expr_lev依存
  | CompositeHeadType        // Array/Struct/Map。常にsuffix可
  | CompositeHeadOther       // suffix不可
```

operand、type parser、selector/index/call/type assertion/composite literalの各構築点で
witnessを更新する。parenthesesはGo parserの `unparen` と同じく内側のheadを透過するが、
type assertion witnessは従来どおり消す。最初のcommitではbehaviorとdiagnosticを変えず、
oracleは377 run / 0 failed / 1 skippedのままだった。

## diagnostic gapとbehavior fix

witness化の調査で、upstream Goはsuffixをparseするときに括弧付きtypeへ
`cannot parenthesize type in composite literal` を出すが、gom portにはこのdiagnosticが
ないことを確認した。upstreamはunparen前後のノード同一性を比較するため、witness側にも
rootがparenthesizedかどうかと、unparen後typeのpositionを持つ必要があった。

別commitで `composite_paren` / `composite_head_pos` を `ParsedExpr` に追加し、suffixを
parseする前に同じdiagnosticを出すようにした。oracleには次を追加した。

```go
"package p\nvar x = (T){A: 1}\n"
"package p\nvar x = ((T)){A: 1}\n"
"package p\nvar x = ([]int){1}\n"
"package p\nfunc f() { if (struct{A int}){A: 1}.ok { y() } }\n"
```

結果は381 run / 0 failed / 1 skipped。これにより「parenthesized types in composite
literals」のdiagnostic gapは解消した。

## 性能面の再現

最初は `composite_head_pos` を全ての `ParsedExpr` 構築時に `ast.expr_pos x` で計算した。
すると `TestParserNestingLimit/binary_chain` 付近が時間内に終わらなくなった。binary chainの
ような深い式で、構築のたびにAST root positionを再計算するのはpositional projectionを
繰り返し辿るため、深さに対して重い。immutableなwitness recordへ安易にposition計算を
足すと、Gomでも同じく計算量を変え得ることが分かった。

最終形では diagnosticにpositionが必要なのはparenthesizedな conditional/type headだけとし、
`CompositeHeadOther` では `token.NoPos` のままにする。parenthesis構築時も内側がすでに
parenthesizedなら保持済みpositionを使い、必要な場合だけ `ast.expr_pos` を見る。この変更後、
nesting limit testを含むfull checkは従来どおり数秒で通った。

## `.gomi` / generated artifact

`CompositeLitHead` はdurable private type claimで隠せた。signature driftしたのは
`composite_lit_suffix_ok`、`parse_operand`、`parse_literal_value`、`parse_index_or_slice`、
`try_ident_or_type_body`の5件で、exact claimを更新した。lowercase helperはregeneration時に
自動でprivate claimへ戻るが、一度public declarationが出るとそちらが優先される前回の教訓を
踏まえ、今回は先にtype claimを入れた。

## 検証

repo rootで `sh scripts/check-goparser.sh` を実行し、latest `podhmo/gom` mainとの同期、
`gom fmt`、generated Go再生成、`gom test ast scanner parser`、`go test ./...` まで通った。
最終結果は381 run / 0 failed / 1 skipped。
