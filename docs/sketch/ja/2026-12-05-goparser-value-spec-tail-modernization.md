# goparser value spec tail modernization メモ

2026-12-05。switch case clause modernizationに続き、const/var declarationのvalue spec tailが `(typ, values)` tupleとempty list sentinelでinitializer absenceを表していた構造をparser-internal sum typeへ分けた観測。

## 先に洗った valid / invalid case

既存 valid oracleは次を覆っていた。

- `const x = 1`
- `const x int = 1 + 2*3`
- grouped const
- `var x int`
- `var x = -1`
- `var x, y = 1, 2`

ただしinitializerを持たないconstは未カバーだったため追加した。

```go
package p
const x
```

Go parserはこれをsyntax errorにしない。empty valuesとinitializer absenceの区別が必要な代表ケースである。

invalid側には `var x` を追加した。

```go
package p
var x
```

varではinitializerがなければtypeが必要で、Go parserはmissing typeをrecoverする。既存の `var x ) = 1` とは別の、type自体がない単純な経路。

## やったこと

- `ValueSpecTail` sum typeを導入し、次に閉じた。
  - `ValueSpecNoInitializer (Option ast.Expr)`
  - `ValueSpecInitializer ValueSpecInitializerData`
- initializer expression listは `ExprList1` で保持する。`var x =` のようなinvalid入力でもparserは `BadExpr` を1個作るため、nonempty invariantが成立する。
- `parse_value_initializer_opt` が `=` の有無だけを見てtail alternativeを作る。const/varそれぞれのtype recognitionは `parse_value_tail` に残し、initializer分岐の重複は消した。
- `value_spec_tail_boundary` だけがinitializer absenceをGo-shaped empty `values` sliceへ落とす。
- behavior/diagnosticは変えていない。

## 設計のtrade-off

この箇所にはrange/type-switchのような後段での再解釈はない。それでも `(Option typ, List values)` では「initializerがない」と「initializer listが空」が区別できず、parser-internal stateとしてempty listを読む必要があった。今回の変更はbroad control-flow rewriteより小さいが、declaration grammarでも同じsentinel patternが残っていたことを示す。

initializerの `=` positionはinternal treeへ保持しなかった。Go ASTの `ValueSpec` はassign位置を持たず、現在のdiagnosticもその位置を使わない。したがってinternal treeは完全なconcrete syntax treeではなく、「後段の判断とboundary loweringに必要なparser domain data」に留めている。完全なsource fidelityが必要になればassign positionを足せるが、今回は使われないfieldを増やさない判断をした。

constとvarのtype recognitionの非対称性は残る。constは `try_ident_or_type` でtypeらしきものをoptionalに読み、varは `=` がなければtypeを必須として読む。この違いはgrammar/error recovery由来なので、共通のinitializer判定だけをhelperへ分けた。

## `.gomi` とgenerated artifactの観測

新しいinternal typeは durable claimで隠した。

```gomi
//gom:private type ValueSpecInitializerData
//gom:private type ValueSpecTail
```

signatureが変わったexact private claimは `parse_value_tail` の1件だけだった。helper追加によるpublic surface漏れはなく、`gom info` はwarningなしになった。durable type claimを先に足す運用が安定してきたので、今回のinterface管理コストは小さかった。

generated `parser.go` は `//line` 位置ずれで大きなdiffになったが、 `.gom` の実装差分は35行程度。generated artifactを手で修正する必要はなかった。

## 観測したGom機能の充足・不足

- 充足: initializer presenceを2 constructorのsum typeで表せた。`value_spec_tail_boundary` がexhaustiveなので、将来alternativeが増えてもlowering漏れはcompile errorになる。
- 充足: `ExprList1` がdeclaration initializerにもそのまま使えた。式listはinvalid recoveryでもemptyにならないというparser invariantを、ここでも型へ入れられた。
- 充足: const/var共通の `=` 分岐を小さなhelperへ分けられた。curried functionと `Option` payloadで十分に書け、compiler bugやinterop不足は出なかった。
- 摩擦: `ValueSpecNoInitializer (Option ast.Expr)` はpositional payloadなので、recordほどfield名が読み取りやすくない。一方で1 fieldだけのrecordを足すのも冗長で、今回はpositionalを選んだ。Gomのstyleとしてどちらを推すかはまだ明確な結論がない。

## 検証

- `gom test parser` は 273 run / 0 failed / 1 skipped。
- repo root の `sh scripts/check-goparser.sh` では generated artifact再生成、`gom test ast scanner parser`、`go test ./...` まで通った。全体では 374 run / 0 failed / 1 skipped。

behavior/diagnosticを変える変更は入れていない。bare const、typed/untyped initializer、複数initializer、missing var typeのrecoveryをGo oracleで確認した。
