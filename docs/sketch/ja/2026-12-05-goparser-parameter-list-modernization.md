# goparser: parameter list の parser-internal tree 化

## 対象

`parse_parameters` は function type、interface method spec、function declaration
receiver/result list で共通に使われる。変更前は parser 内部で次の Go AST 表現を
直接返していた。

- result list がない場合: nil `*ast.FieldList`
- 括弧付き list: 実際の `(` / `)` position を持つ `ast.FieldList`
- 括弧なし単一 result type: `opening` / `closing` が `token.NoPos` の合成 `ast.FieldList`

nil と `NoPos` は Go AST boundary では必要だが、parser の内部状態としては
「absent」「parenthesized」「single type」の区別を失う。

## 変更

`ParsedParameterList` を導入し、3 分岐を closed sum type で表した。

```gom
type ParameterListData = { opening: token.Pos, list: List (Ptr ast.Field), closing: token.Pos }

type ParsedParameterList =
  | ParameterListAbsent
  | ParameterListParenthesized ParameterListData
  | ParameterListSingleType ast.Expr
```

`parameter_list_boundary` だけが nil `FieldList` または `NoPos` parentheses を
作る。`parse_func_type_after_keyword`、`parse_method_spec`、`parse_func_decl` は
boundary 経由で従来の `ast.FuncType` / `ast.FuncDecl` を組み立てる。

最初の commit では behavior と diagnostic を変えていない。oracle は新規 case を
追加しなかった。既存 valid coverage に no result、単一 result、括弧付き複数
result、method receiver、function literal が含まれ、invalid coverage に
`func f() (...int)` の variadic result もあるため、この分岐の回帰は既存 oracle で
検出できる。

## 観測

### うまくいった点

- この箇所は leaf の parameter field 生成を変えずに、list shape だけを閉じた
  分岐へ置き換えられた。小さい modernization としてはちょうどよい粒度だった。
- `ParameterListParenthesized` は空 list を valid な shape として保持できる。
  empty list と absent を混ぜなくてよい。
- `.gomi` では新しい内部 type 2 件を durable `//gom:private type ...` claim で
  隠せた。exact private claim が stale になったのは `parse_parameters` 1 件だけで、
  更新は小さかった。
- `gom check` / oracle / `go test ./...` は一度で通った。compiler や Go interop の
  新しい不具合は観測しなかった。

### 残る制限

- `ParameterListSingleType` は `ast.Expr` を保持する。type grammar 全体を
  parser-internal type tree にする話は、type parameter constraint や composite
  literal head recognition とも絡む大きな別件なのでここでは扱わない。
- receiver の absent は `parse_func_decl` 内で依然として nil receiver を作る。
  ただしそれは `ast.FuncDecl` boundary 直前の分岐であり、`parse_parameters`
  の返り値を通じて nil sentinel が流れる構造ではなくなった。
- generated `parser.go` は例によって `//line` position shift が大きく、実質 50 行
  程度の `.gom` 変更でも大きな diff になる。hand edit はしていない。

## 検証

repo root で `sh scripts/check-goparser.sh` を実行し、latest `podhmo/gom` main との
同期、`gom fmt`、generated Go 再生成、`gom test ast scanner parser`、
`go test ./...` まで通った。結果は 377 run / 0 failed / 1 skipped。
