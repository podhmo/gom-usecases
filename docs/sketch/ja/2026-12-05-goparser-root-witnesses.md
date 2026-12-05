# goparser: composite head / embedded type root の witness を閉じた記録

2026-12-05

## 対象

`TypeInstanceTree` 化の後続として、2か所の parser-internal state をさらに閉じた。

1. composite literal head の parenthesization と head position
2. interface embedded element / type-set term の type root

どちらも挙動と diagnostic を変えていない。最終検証は `sh scripts/check-goparser.sh` で 446 run / 0 failed / 1 skipped、`go test ./...` passed。

## composite head witness

以前の `ParsedExpr` は次の 3 field を持っていた。

- `composite_head: CompositeLitHead`
- `composite_head_pos: Option token.Pos`
- `parenthesized: Bool`

この表現では、`parenthesized = true` かつ type-like head なのに `composite_head_pos = None` という、使用側で意味を持たない状態も表現できた。今回は `CompositeHeadWitness` に置き換えた。

- `CompositeHeadUnparenthesized CompositeLitHead`
- `CompositeHeadParenOther`
- `CompositeHeadParenConditional token.Pos`
- `CompositeHeadParenType token.Pos`

type-like な parenthesized headだけが positionを必須で持つ。`CompositeHeadParenOther` は positionを持たないので、dummyの `None` や使われない `token.Pos` を入れなくなった。go/defer の「must not be parenthesized」判定も同じ witness から読むため、root parenthesizationの所有者は1つになった。

nested parenthesesでは最初のtype-like head positionを保持する。これは upstream の diagnostic positionを変えないために必要な挙動で、新しいsum typeでも constructorを変えずに伝播できる。

## embedded type root

以前の `EmbeddedTypeElem` は `EmbeddedTermTypeName TypeNameShape` と `EmbeddedTermType ast.Expr` に分かれていた。また `EmbeddedTermTilde` の payloadは `ast.Expr` だったため、`~pkg.T[int]` では type instance rootが早くASTへ落ちていた。

今回は root 用に `EmbeddedTypeRoot` を足した。

- `EmbeddedTypeRootName TypeNameShape`
- `EmbeddedTypeRootOther ast.Expr`

`EmbeddedTermType` と `EmbeddedTermTilde` はどちらもこの rootを持つ。これで `pkg.T[int] | ...`、`~pkg.T[int]`、type parameter constraintのunion左辺でも、type instance rootは `TypeInstanceTree` のまま union treeへ入る。`EmbeddedTermTypeName` constructorは重複なので消した。

`parse_type_root` は identifier rootだけ `parse_qualified_ident_shape` を直接呼ぶ。これは upstream `tryIdentOrType` のidentifier branchに対応するため、`nest_enter` / `nest_dec` を手動で保存している。nesting limitに既に達している場合は `parse_type` 側へ落とす。一度目の `nest_enter` 失敗が bailoutを立て、二度目は即座に失敗するだけなので diagnosticは増えない。

oracleには次を追加した。

- `type I10 interface{ ~pkg.T[int] }`
- `type I11 interface{ ~pair[int, string] | pkg.U[bool] }`
- `type TPQualifiedUnion[P pkg.T[int] | ~pkg.U[string]] int`
- `type TPTildeInstance[P ~pair[int, string]] int`

complete recovered ASTとdiagnosticはGo oracleと一致した。

## `.gomi` の再現可能な不整合

`EmbeddedTypeRoot` 追加後、最初に `gom info -o parser/parser.gomi parser` を実行すると、public surfaceに次が出た。

```gom
type EmbeddedTypeRoot =
  | EmbeddedTypeRootName TypeNameShape
  | EmbeddedTypeRootOther ast.Expr
```

しかし `TypeNameShape` は durable private claim済みで public surfaceには出ない。したがって生成された `.gomi` 自体が次で compile error になった。

```text
E0201 undefined type `TypeNameShape`
```

再現手順:

1. private type Aを参照する constructorを持つ internal type Bを追加する
2. Bの durable `//gom:private type B` を入れる前に `gom info -o ...` を実行する
3. public declarationに Bが出るが、参照先 Aはprivateのまま残る
4. `gom test` / `gom check` が `.gomi` の E0201 で失敗する

今回の修正手順は、従来どおり `//gom:private type EmbeddedTypeRoot` を追加し、生成済みの public declaration block全体を消してから `gom info` を再実行することだった。再実行後は warnings 0で安定した。

これは単なるpublic/private漏れより強い不整合である。`gom info` が「それ自身ではtype checkできないinterface file」を生成し得る。少なくとも、public typeがprivate typeを参照する場合は warningを出すか、依存closureをpublicにするか、private claimがないtypeをそもそも出力しない選択がほしい。現状は手動repairが必要な toolchain gapである。

## 観測

Gomのsum typeは、「positionがあるalternative」と「positionを持たないalternative」を分けることで、OptionとBoolの組が許してしまう meaningless stateを消せた。特に `CompositeHeadParenOther` のように payloadなし constructorにできるのが有効だった。

一方で、この種の内部typeを増やすほど `.gomi` 管理が bottleneckになる。durable type claim自体は有効だが、初回追加時のpublic draftと、参照closureを考えないpublic outputが事故源である。parser-internal modernizationを進める上で、compiler本体より interface file toolingの方が大きな摩擦になっている。
