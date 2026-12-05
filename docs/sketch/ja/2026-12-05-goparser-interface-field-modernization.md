# goparser: interface field modernization

## 対象

`parse_method_spec` はinterface内部のmethod specとembedded typeを両方とも最初から
Go-shaped `ast.Field` として組み立てていた。methodでは `tag = Go.nil ()`、embedded typeでは
`names = []` になり、doc/commentは後から `with_field_doc_comment` でrecord copyして埋めていた。
これはparser内部の意味ではなく、Go AST boundaryの表現を先に作って後修整する構造だった。

## behavior preserving refactor

interface fieldをparser-internal treeへ分けた。

```gom
type InterfaceMethodSpec = {
  name: Ptr ast.Ident,
  params: ParsedParameterList,
  results: ParsedParameterList,
}

type InterfaceElementShape =
  | InterfaceMethod InterfaceMethodSpec
  | InterfaceEmbedded ast.Expr

type ParsedInterfaceField = {
  doc: Ptr ast.CommentGroup,
  shape: InterfaceElementShape,
  comment: Ptr ast.CommentGroup,
}
```

`interface_field_boundary` でだけ `ast.Field` を作る。methodの `FuncType.func = token.NoPos`、
`type_params = Go.nil ()`、`tag = Go.nil ()`、embeddedのempty `names` は全てboundary表現になった。
method params/resultsは `ParsedParameterList` のまま保持し、nil `FieldList` への変換もboundaryに寄せた。

最初のcommitではbehavior/diagnosticを変えず、393 run / 0 failed / 1 skippedを維持した。

## embedded unionのbehavior fix

調査中に、IDENTから始まるembedded typeでunion tailを読めていないgapを確認した。再現は次の3件。

```go
"package p\ntype I5 interface{ int | string }\n"
"package p\ntype I6 interface{ pkg.T | ~int }\n"
"package p\ntype I7 interface{ pair[int, string] | int }\n"
```

修正前はいずれも `|` の位置で `expected ';', found '|'` になり、Go oracleはerrorなしだった。
upstreamは `parseMethodSpec` がembedded typeを返した場合に `embeddedElem(f.Type)` でunion tailを
続けて読む。gom portでも `InterfaceEmbedded typ` の場合だけ `parse_embedded_elem_tail` を適用し、
method specには適用しないようにした。これは別commitのbehavior fixで、oracleは396 run /
0 failed / 1 skippedになった。

TILDEやtype keyword以外のtype startから始まるelementは従来どおり `parse_embedded_elem` を使う。
upstream同様、これらのfieldにはleading docを付けない。IDENT開始のembedded typeだけdocを持つのは
upstreamの `parseMethodSpec` 経路に合わせたもので、ここではbehaviorを変えていない。

## `.gomi` の摩擦

`InterfaceElementShape`、`InterfaceMethodSpec`、`ParsedInterfaceField` はdurable private type claimで
隠せた。一方、`parse_interface_fields_loop` はexact private claimが古いままだったため、
`gom info` がW0005を出し、一度public declarationを生成した。

```text
stale private claim for `parse_interface_fields_loop` — the implementation declaration changed,
so the member returned to the draft public surface
```

既知のとおり、public declarationが残ると次のregenerationでもpublic側がauthor intentとして優先される。
今回もpublic declarationを消し、新しいexact private claimを入れてから `gom info parser` を再実行する
手動対応が必要だった。durable type claimは有効だが、引数の内部型を変えるhelperではexact claim更新が
依然としてoperation上の負担になる。

## interface method type parameterのbehavior fix

`interface{ M[T any](x T) }` はupstreamでは `interface method must have no type parameters` になるが、
gom portはembedded instantiated typeとして扱っていた。`[` の最初のexpressionが単なるidentで、
その後ろがCOMMA/RBRACK以外ならgeneric methodのtype parameter listとみなすupstream heuristicをportし、
既存の `parse_type_parameters_after_first` でrecoveryしてから同じdiagnosticを出すようにした。
recovered ASTとposition/messageをoracle比較するcaseを追加し、397 run / 0 failed / 1 skippedになった。
type parameter list自体はGo ASTのmethod typeへは残さず、従来どおり `type_params = Go.nil ()` の
boundary表現に落とす。

## 残るgap

## 検証

repo rootで `sh scripts/check-goparser.sh` を実行し、latest `podhmo/gom` mainとの同期、
`gom fmt`、generated Go再生成、`gom test ast scanner parser`、`go test ./...` まで通った。
最終結果は397 run / 0 failed / 1 skipped。
