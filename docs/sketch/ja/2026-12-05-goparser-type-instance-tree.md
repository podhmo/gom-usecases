# goparser: qualified type name / type instance を parser-internal tree 化した記録

2026-12-05

## 対象

`parse_qualified_ident` / `parse_type_instance` は、qualified type name と type instance を直接 `ast.ExprIdent` / `ast.ExprSelector` / `ast.ExprIndex` / `ast.ExprIndexList` として組み立てていた。その結果、struct field、parameter declaration、interface embedded type 側でも、まだ parser 上の意味が決まっていない値を Go-shaped AST 経由で配線していた。

今回は type name と type instance の root を parser-internal tree として表し、Go-shaped AST への変換を boundary function に集めた。挙動と diagnostic は変えていない。

## 内部表現

中心は次の 3 型である。

- `TypeNameTree`: unqualified identifier か qualified identifier
- `TypeInstanceTree`: type name root、`[` `]` の位置、type argument list
- `TypeNameShape`: instance を伴わない type name か type instance

`TypeInstanceTree.x` は `ast.Expr` ではなく `TypeNameTree` である。今回対象にした grammar path では type instance の root は必ず qualified/unqualified type nameなので、この invariant を型に入れた。empty type argument list は内部では `args = []` のまま保持し、対応する `BadExpr` は `type_instance_tree_boundary` でだけ作る。

struct embedded type は `StructEmbeddedType` で表す。type name/instance そのものか、1 段の pointer かだけを持つ。upstream parser は embedded type の parentheses を error recovery で剥がすため、parentheses は internal shape に入れない。

interface embedded element と type set は `EmbeddedTypeElem` で表す。type name root、`ast.Expr` へ先行変換したその他の type、`~`、union を constructor として持つ。union は `EmbeddedUnionData` を `Ptr` 経由で持つ再帰 tree である。

## 配線を変えた場所

- `parse_array_field_or_type_instance` の `TypeInstanceOnly` は `TypeInstanceTree` を持つ。`name [T]` が named array field か embedded type instance かを決めるまでは index expression にしない。
- parameter declaration で `pkg.T` / `pkg.T[...]` を読む経路は、selector AST を先に作らず `parse_qualified_ident_shape` を使う。
- struct field では embedded type instance、qualified embedded type、pointer embedded type、parentheses recovery が `StructEmbeddedType` に入る。
- interface field では embedded type instanceを `InterfaceEmbedded EmbeddedTypeElem` に入れる。generic method error recoveryとの ambiguity がある first bracket element は、従来どおり一旦 expression として読む。
- union tail は `ast.ExprBinary` を逐次組み立てるのではなく、`EmbeddedTypeUnion` の tree を左結合で作り、`embedded_elem_boundary` で再帰的に Go AST へ落とす。

## oracle coverage

既存 case に加えて、次の valid caseを追加した。

- `type L2 pkg.Outer[pair[int, string], *pkg.Inner[bool]]`
- `func fi(pkg.Type[int]) {}`
- `type S6 struct { pkg.Type[int]; pair[string, bool]; *pkg.Type[int] }`
- `type I8 interface{ pkg.T[int, string] }`
- `type I9 interface{ pkg.T[int] | pair[string, bool] }`

invalid case は qualified/unqualified、empty/malformed type argument list、struct/interface embedded typeを追加した。

- `type X pkg.T[]`
- `type X pkg.T[int string]`
- `type X pkg.T[int\nstring]`
- `type S struct { T[] }`
- `type S struct { pkg.T[] }`
- `type S struct { pkg.T[int string] }`
- `type I interface { T[] }`
- `type I interface { pkg.T[] }`
- `type I interface { pkg.T[int string] }`

これらはすべて Go oracle と complete recovered AST / diagnostic が一致した。`struct { T[] }` は empty type instanceではなく、upstreamの ambiguity rule により array type field の incomplete parse として扱われる。一方 `struct { pkg.T[] }` は qualified type instanceなので empty type argument list の diagnostic になる。この違いも oracle で固定した。

## うまくいったこと

- type instance root が type nameであることを `TypeInstanceTree.x: TypeNameTree` に書けた。`ast.Expr` なら何でも入る所を、parser の grammar invariant として閉じられた。
- `StructEmbeddedType` は invalid parentheses recovery を外側に残しつつ、valid embedded typeの alternatives だけを constructor にできた。
- union tree は `Ptr EmbeddedUnionData` で表現できた。`TypeParamShape` のときと同じく、Gom の sum type + explicit indirection で小さい再帰 tree を作れる。
- `EmbeddedUnionData` は `EmbeddedTypeElem` より先に宣言し、まだ後ろにある type を field type として参照できた。この forward reference が使えると、レコードデータと sum constructorを近くに置ける。
- `.gomi` では新しい internal type を durable `//gom:private type T` で隠せた。最終的には `gom info` が warnings 0 で安定した。

## 迂回・手動対応・不整合

### `.gomi` の bootstrapping

最初に durable type claim と exact fn claim を追加して `gom info` だけを実行したとき、新しい internal type と stale signature を持つ関数が public draft に残った。具体的には `TypeNameTree` / `TypeInstanceTree` / `TypeNameShape` / `EmbeddedUnionData` / `EmbeddedTypeElem` / `StructEmbeddedType` と、`finish_interface_type_instance` / `parse_embedded_elem*` が public surface に出た。

再現手順は次の通りである。

1. internal typeを `.gom` に追加し、それらを使う既存 private function の signature を変える
2. `.gomi` に durable `//gom:private type T` と新しい exact fn claimを追加する
3. まだ public declaration block が残っている `.gomi` に対して `gom info -o parser/parser.gomi parser` を実行する

この状態では warning は出ないが、追加した private type claim と exact fn claim が出力から落ち、public type/function declaration が残った。今回は過去の方針どおり whole-line anchor ではなく block 全体を単位として public declaration block を除去し、その後で `gom info` を再実行した。再実行後は private claimが保存され、warnings 0 で安定した。

観測として、durable type claim は「一度 public draft に出た宣言がある input」に対する bootstrappingまでは面倒を見ないように見える。少なくとも今回の interdependent な type/function claimでは、手動で public blockを消す一段が必要だった。ここは compiler/toolchain 側で改善できるなら feature gap である。

### embedded guide sync

今回のCIでは、作業中に upstream `podhmo/gom` main 側の `project-layout.md` が更新され、`gom guide -o .devin/skills` が `exists with different contents` で exit 2 になった。localでは少し前の upstream snapshot で検証していたため、CIとの間で compiler/main の基準時点がずれた。

再現は、repo内の embedded guide が upstream latest と異なる状態で `sh scripts/check-goparser.sh` を実行することである。`gom guide` は stale file を上書きせず exit 2 で止まるため、今回は upstream `skills/gom-agent-guide/references/project-layout.md` を repo側へ copy してから script を再実行した。再実行後は 442 run / 0 failed / 1 skipped で通った。

latest-only運用では upstream main の移動に追従する必要があるが、guide更新だけで script が進まず、copy手順を利用者が知っている必要がある。安全側の挙動ではあるものの、自動 sync を標準 scriptに謳うなら update mode か分かりやすい recovery instruction がほしい workflow gap である。

### record literal ambiguity

`EmbeddedUnionData { x = ..., op_pos = ..., y = ... }` を type prefix なしで書くと、`ast.BinaryExpr` が同じ `x` / `op_pos` / `y` field を持つため E0407 になった。これは compiler の ambiguity detection として正しい。今回は `Ptr.make (EmbeddedUnionData { ... })` と明示して解決した。

一方で、constructor argument の expected type は `Ptr EmbeddedUnionData` だったため、人間には一意に見える。expected typeから record literalを絞る余地があるかは compiler design の論点である。少なくとも現状では type prefix が必要。

### nesting count

`parse_embedded_term` で identifier rootを `try_ident_or_type` から直接 `parse_qualified_ident_shape` へ分けると、upstream `tryIdentOrType` が持つ `incNestLev/decNestLev` を通らなくなる。今回は identifier branch だけ手動で `nest_enter` / `nest_dec` を保存した。

これは behavior preserving に必要な小さい invariant だが、型では表せていない。`parse_qualified_ident_shape` 自体は nesting を管理しないので、呼び出し側が upstream のどの wrapper に相当するかを知っている必要がある。今回の oracle では max nesting depth caseは通ったが、embedded type nameだけを深く積む直接的な caseはない。

### まだASTへ早く落ちる場所

`EmbeddedTermTilde` の payload と `EmbeddedTermType` は `ast.Expr` である。例えば `~pkg.T[int]` や array/map/struct type は、ここではまだ type parser の通常 boundary を通る。また interface embedded type instanceの first bracket element は generic method error recoveryとの ambiguity のため upstreamどおり expression parserで読む。そのため `TypeInstanceTree.args` は「type argument専用の internal tree」ではなく `List ast.Expr` である。

今回分けたのは qualified type name/type instance rootであり、type grammar 全体を parser-internal tree化したわけではない。type argument listや tilde payloadまで閉じた型にするには、`parse_type` 自体の返り値を root-shape付きの内部表現へ変える広域 rewrite が必要になる。今回は混ぜなかった。

## 観測

Gom の sum type/record は、Go ASTの openな `ast.Expr` より先に「この parser pathでは rootが type nameに限られる」という局部 invariant を書くのに向いている。特に struct field の `name [T]` ambiguityでは、array typeと type instanceを別 constructor にしたまま boundaryまで進められるのが有効だった。

一方で、今回の内部表現は完全な type syntax treeではない。upstream parser が ambiguity recovery のために expression parserへ切り替える場所では、内部 treeへ強く寄せすぎると挙動を変えずに写すのが難しい。root-shapeだけを分け、type argumentやその他の type syntaxは `ast.Expr` に残す構成が、現状の incrementとしてはちょうどよい境界だった。
