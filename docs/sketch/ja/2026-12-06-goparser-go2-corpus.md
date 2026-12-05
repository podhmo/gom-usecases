# goparser: go2 corpus監査とtype parameter recovery

2026-12-06

## 対象

GOROOT `go/parser/testdata` の `.go2` file 15件を inventory した。Go 1.27.1 の `go/parser` を mode `ParseComments|SkipObjectResolution` で通すと、valid 9件、intentionally invalid 6件だった。

valid:

- `chans.go2`
- `interface.go2`
- `issue49174.go2`
- `linalg.go2`
- `map.go2`
- `metrics.go2`
- `set.go2`
- `slices.go2`
- `sort.go2`

invalid:

- `issue49175.go2`
- `issue49482.go2`
- `issue50427.go2`
- `issue69506.go2`
- `tparams.go2`
- `typeset.go2`

最初の matrix では 11/15 が AST/error まで一致し、4件だけずれた。ずれたのは `issue49174.go2`、`issue49175.go2`、`typeset.go2`、`tparams.go2` だった。`issue49482.go2` と `issue50427.go2`、`issue69506.go2` は最初から recovered AST/error列まで一致していた。

## 見つかった差分と対応

### array typeで始まるtype parameter constraintのunion

`func _[_ []int | int]() {}` が valid なのに、goparser は `[]int` だけを constraint にし、残りの `int` を別parameterとして recoveryしていた。

原因は、type parameter名の直後が `[` の場合に走る array-type-vs-type-instance ambiguity側が `| tail` を見ていなかったことである。upstream `parseParamDecl` は `[name] type "|"` の最後で type set tailを読む。これに合わせ、`parse_param_decl` へ `type_sets_ok` を渡し、`type_set_tail_type` / `param_regular_type_with_tail` で closing tokenが `]` のときだけ tailを読むようにした。

### type parameter名後のarray/type instance ambiguity

`type t [t [0]]t` で upstreamは `t[0]` を type-only expressionとみなし、`missing type parameter name or invalid array length` を出す。goparserは `t` をparameter名、`[0]` をarray lengthとみなし、さらに closing `]` の直前で別errorを出していた。

原因は、type spec側が最初の識別子をtype parameter名として抽出したあと、`parse_type_param_after_name` が `[` を無条件にconstraint typeの開始として扱っていたことである。upstreamと同じく、この位置でも `parse_array_field_or_type_instance` を使い、要素typeが続かなければ type instanceへ倒すようにした。

### 名前なしtype set constraintのrecovery

`type _[_ t, ~t] t` や `type _[_ t|t, t |t] t` で、upstreamは名前なしconstraintに placeholder `_` を入れて `missing type parameter name` を出す。goparserは `~` を expected `)` errorにしたり、unionの先頭identifierをparameter名と誤認したりしていた。

`parse_param_decl` を upstream の type parameter専用分岐へ近づけた。type setが許可される listでは、先頭 `~` を type-only constraintとして読み、identifierの直後が `|` の場合もそのidentifierを名前ではなくunionの最初の項として読む。既存の `ParamTypeOnly` から placeholder `_` を作る distributionがそのまま使えた。

### array field trailing commaとerror cap

`tparams.go2` だけは upstreamが空の recovered `File` を返す。これは parse不能という意味ではなく、default modeの same-line suppression後に 11件目まで記録され、12件目でerror cap bailoutへ入るためだった。goparserは upstreamにある `unexpected comma; expecting ]` を1件欠いていたため、bailoutへ入らず full ASTを返していた。

欠けていたのは `type _ struct { t [n,]byte }` のdiagnosticである。array-type-vs-type-instance ambiguityでは trailing commaは type instance側では許されるが、array type側へ確定したときだけerrorになる。`ArrayFieldArgs` に `trailing_comma: Option token.Pos` を持たせ、`parse_array_field_args_loop` で comma位置を保持し、array typeへ確定した場合だけ `unexpected comma; expecting ]` を出すようにした。この1件を足すと、upstreamと同じerror capへ入り、`tparams.go2` も空の recovered `File` まで一致した。

## Gom観測

- `ArrayFieldArgs` のように、listとoptional trailing commaを小さいrecordへまとめるだけで、sentinel positionなしに upstreamの状態を表せた。
- type-only / named / name-only parameterは既存の `ParamPart` sum typeに乗った。新しいbooleanやparallel optionを増やさずに upstream分岐を写せた。
- `parse_array_field_args_loop` のsignature変更では、latest compilerの `gom info --repair-private` が stale exact private claimを `... -> ArrayFieldArgs` へ書き換えた。手でcanonical declarationを写さずに済んだ。新しい internal type `ArrayFieldArgs` だけは先に durable `//gom:private type ArrayFieldArgs` を追加した。
- generated `parser.go` は数行のparser変更でも `//line` shiftで大きなdiffになる。これは既知のreview costで、今回も挙動は変わっていない。

## 永続oracle

`parser/corpus_test.go` に upstream `.go2` corpus testを追加した。file名はhardcodeせず、GOROOTの `testdata/*.go2` を列挙する。valid/invalidもupstream parserの結果で分岐し、complete recovered ASTとerror position/message列を比較する。

最小再現としては次を既存oracleへ追加した。

- `func _[_ []int | int]() {}`
- `func _[_ int | []int]() {}`
- `type t [t [0]]t`
- `type _[_ t, ~t] t`
- `type _[_ t|t, t |t] t`
- `type S struct { t [n,]byte }`

## 検証

repo root で次を実行した。

```sh
GOM_BIN=/tmp/gom-main-1589eb7 GOM_MODULE_REF=1589eb7a7598065bba60bef19a9753ac3d9e22eb sh scripts/check-goparser.sh
```

結果は `gom test` 500 run / 0 failed / 1 skipped / warnings 0、`go test ./...` passed。`.go2` corpus 15件すべてが AST/error列まで一致した。upstream compiler commitは `1589eb7a7598065bba60bef19a9753ac3d9e22eb`、runtime pseudo-versionは `v0.0.0-20261205164252-1589eb7a7598` である。
