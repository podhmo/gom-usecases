# goparser: parameter ellipsisの内部表現

## 対象

parameter listのellipsis validationは、typeを一度 `ast.ExprEllipsis` として作り、
`sanitize_ellipsis_type` でGo-shaped ASTをmatchして位置や要素型を取り出していた。
しかしellipsisは `parse_ellipsis_type` がparameter contextで直接作る構文なので、
parser-internalな型として保持できる。

## 実装

parameter/type-parameter専用の内部sum typeを追加した。

```gom
type EllipsisTypeData = { ellipsis: token.Pos, elt: ast.Expr }

type ParamType =
  | ParamRegularType ast.Expr
  | ParamEllipsisType EllipsisTypeData
```

`ParamNamed` / `ParamTypeOnly` / `NamedParam` は `ast.Expr` ではなく `ParamType` を持つ。
`sanitize_ellipsis_type` は `ParamEllipsisType` を直接見て、invalidな場合だけ
`ParamRegularType (ast.ExprBad ...)` へ落とす。validなellipsisや通常型がGo-shaped ASTへ
落ちるのは、unnamed parameter groupingや`make_field`に入るboundaryだけにした。

behavior/diagnosticは変えていない。既存oracleが次をcoverしていたため、今回はcase追加なしで十分と判断した。

```go
"package p\nfunc f(a ...int, b string) {}\n"  // final以外の...
"package p\nfunc f() (...int) { return nil }\n" // resultではinvalid
"package p\ntype T[P ...int] int\n"             // type parameterではinvalid
```

結果は408 run / 0 failed / 1 skippedのまま。

## Gom言語/compiler面の観測

`ParamType` をsum typeにすると、`distribute_param_types_loop`、grouping、sanitizer、
type equality、AST boundaryの全通過点で型エラーが出た。必須fieldの追加と同様に、
「内部表現を変えたのに一部だけASTのまま」という状態をcompilerが残させないのは好適だった。

一方で `.gomi` のexact private claimはsignature変更に弱いままだった。今回も
`distribute_param_types_loop` など5件についてW0005が出て、public declarationが生成された。
再現手順は次のとおり。

1. durable private type claimだけ先に足して `gom info parser` を実行する
2. signatureが変わったhelperの旧exact claimがW0005になる
3. `.gomi` 末尾へpublic declarationが生成される
4. public declarationを消し、新しいsignatureのexact private claimを足して再実行する

この運用では意図しないpublic APIを防げるが、signature変更を伴う内部refactorでは毎回手作業になる。
型そのもののdurable claimは有効で、`EllipsisTypeData` / `ParamType` はfieldやvariant変更をしても
public surfaceへ出ない。

修復時の操作ミスも記録しておく。public declarationを消すとき、先頭のexact private claim内にある
`fn parse_ellipsis_type` という文字列へsubstring matchで削除範囲を開始すると、type claim群と
public constant宣言まで消え、generated Goでは `ParseComments` / `ParseExpr` などがundefinedになる。
今回は `.gomi` をHEADから復元し、exact claim更新とdurable type claim追加だけを再適用して直した。
`.gomi` の手動修復は宣言本体の行頭位置を確認しながら行う必要がある。

## 検証

`gom test parser` は307 run / 0 failed / 1 skipped。repo rootの
`sh scripts/check-goparser.sh` ではgenerated Go再生成と `go test ./...` を含めて確認する。
