# goparser: type parameter heuristicのBool witnessを閉じる

2026-12-06

## 対象

type parameter listとarray lengthのambiguity heuristicでは、upstream `go/parser` の `isTypeElem` 相当だけを残したcompressed shapeを使っている。以前の `TypeParamShape` は形そのものをsum typeで表していたが、末端のtype-element判定は次のBoolとして残っていた。

- `TypeParamCallArg.type_elem`
- `TypeParamBinaryShape.x_type_elem`
- `TypeParamBinaryShape.y_type_elem`
- `TypeShapeOther Bool`

このうち `x_type_elem` は `x_shape` から再計算できる重複状態で、`TypeShapeOther Bool` はtrue/falseだけでは意味が読み取りにくい状態だった。

## 変更

`TypeElemWitness` を追加し、type elementであることがsyntax上確定する状態と、ordinary value expressionにもなり得る状態を分けた。

```gom
type TypeElemWitness =
  | TypeElemDefinitely
  | TypeElemAmbiguous
```

`TypeParamShape` からはBool payloadを除き、type-only shapeを `TypeShapeTypeElement`、それ以外を `TypeShapeOther` とした。binary shapeでは左辺のtype-element性を保存せず、必要時に `x_shape` から再計算する。右辺とcall argumentにはcompressed witnessだけを持たせる。これはupstreamの `isTypeElem` が必要とする情報量と一致し、expression tree全体を再帰的に複製しない。

`force` はupstream `extractName` の制御flowをそのまま写す引数なので、今回はBoolのまま残した。domain stateとして保存・合成しているtype-element判定だけを対象にした。

## Gom観測

- recursive shapeから重複した `x_type_elem` を落としても、`type_elem_witness_or` で必要な合成を短く書けた。parallel Boolを消す対象としては十分小さい単位だった。
- `TypeShapeOther Bool` を2つのconstructorへ分けると、call siteで `true` / `false` の意味を読み戻す必要がなくなった。
- 新しい internal type `TypeElemWitness` だけは先に durable `//gom:private type TypeElemWitness` を追加した。その後の `gom info --repair-private` はstaleな `type_param_shape_type_elem` のexact claimを `TypeElemWitness` 返りへ修復し、新しいhelperのexact private claimもinterfaceへ残さず canonical declarationとして追加した。
- generated `parser.go` は数行のtype変更でも `//line` shiftで大きなdiffになる。挙動変更はない。

## 検証

repo root で次を実行した。

```sh
GOM_BIN=/tmp/gom-main-1589eb7 GOM_MODULE_REF=1589eb7a7598065bba60bef19a9753ac3d9e22eb sh scripts/check-goparser.sh
```

結果は `gom test` 500 run / 0 failed / 1 skipped / warnings 0、`go test ./...` passed。既存のtype parameter oracle、`.src` error corpus、`.go2` corpusを含むため、このrefactorでobservable behaviorは変わっていない。
