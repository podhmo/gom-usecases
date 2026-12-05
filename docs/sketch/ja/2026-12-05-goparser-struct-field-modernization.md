# goparser: struct field の parser-internal tree 化

## 対象

struct field は表面上 `names type tag` の AST 1 種類だが、parser では少なくとも
次の分岐がある。

- `x, y int` のような named field
- `T` / `pkg.T` / `*T` / `pair[int, string]` のような embedded field
- `x [3]int` のような array typeを持つ named field
- `pair[int, string]` のような type instance embedded field
- parenthesized embedded typeを受けた場合の error recovery
- field tagの有無

変更前は embedded field を `names = []` で表し、tag absence を nil `BasicLit` で
表していた。また `name [T]` の曖昧性は `(Option ident, ast.Expr)` で返し、
`Some` なら named、`None` なら embedded/type-only と読み替えていた。この helper は
struct field だけでなく parameter declaration でも共有されている。

## 変更

2段階に分けた。

```gom
type ArrayTypeInstanceShape =
  | ArrayTypeNamed (Ptr ast.Ident) ast.Expr
  | TypeInstanceOnly ast.Expr

type StructFieldShape =
  | StructNamedField StructNamedFieldData
  | StructEmbeddedField ast.Expr
  | StructInvalidField ast.Expr
```

`ArrayTypeInstanceShape` は `name [T]` の曖昧性そのものを閉じる。parameter
declaration 側は `ArrayTypeNamed` を `ParamNamed`、`TypeInstanceOnly` を
`ParamTypeOnly` へ写す。struct field 側は `StructNamedField` / `StructEmbeddedField`
へ写す。

`ParsedStructField` は field shapeと tag を保持し、tag absence は `Option` で表す。
`struct_field_boundary` だけが empty names と nil `BasicLit` を持つ `ast.Field` を
作る。`parse_struct_fields_loop` は boundary前の `ParsedStructField` を集め、
`parse_struct_type` で一括して Go-shaped AST へ落とす。

最初の commit では behavior と diagnostic を変えていない。oracle case は追加しなかった。
既存 valid coverage に named fields、tag付き複数 names、embedded ident/selector/star、
array type field、type instance embedded field、parameter内の array type / type instance
があり、invalid coverage に `(T)` と `*(T)` の embedded type recovery がある。

## `.gomi` の再現メモ

今回は regeneration の運用落とし穴を再現した。

1. 新しい内部 type / helper を実装し、private claim を足す前に `gom info` を実行する
2. `ArrayTypeInstanceShape` / `StructFieldShape` / `ParsedStructField` と、signatureが
   変わった helper が explicit public declaration として `.gomi` へ出る
3. 後から `//gom:private type ...` と exact `//gom:private fn ...` だけを追加して
   `gom info` を実行する
4. explicit public declaration が author intent として優先され、矛盾する private claimは
   warningなしで落ちる
5. public declaration は残るが `ParserState` などの型は private のままなので、次の
   `gom check` は `.gomi` 側で `undefined type ParserState` になる

実際に `sh scripts/check-goparser.sh` は次の形で失敗した。

```text
error[E0201]: undefined type `ParserState`
    --> parser/parser.gomi:342:32
fn finish_struct_field (p: Ref ParserState) ...
```

修正は、accidental explicit public declaration block を消したうえで private claimを
追加し直すことだった。type durable claimだけ足せばよいわけではなく、すでに公開面へ
出た declaration を同時に消す必要がある。compiler docs上の規則としては説明できるが、
claimがwarningなしで消えるのは運用で踏みやすい。少なくとも contradictory private
claim落下時に warning が欲しい。

## 観測

### うまくいった点

- `Option ident + ast.Expr` を返す shared helper は、struct field専用の型にせず
  `ArrayTypeInstanceShape` として閉じるのがちょうどよかった。parameter側とstruct側で
  同じ曖昧性を別のdomain shapeへ写せた。
- tag absenceは小さいが `Option`化しやすく、`None -> Go.nil ()` がboundaryへ集まった。
- sum typeのexhaustive matchにより、named/embedded/invalidの写し忘れがcompile errorに
  なる。

### 不足・摩擦

- `Option (Ptr ast.BasicLit)` の新しいインスタンス化により、generated `externs.go` に
  `rt.RegisterADTConstructors` blockが増えた。correctness上は問題ないが、internal typeを
  増やすとgenerated artifactに型 instantiation noiseが出る。
- `.gomi` exact private claimは今回 5 件driftした。新規type自体はdurable claimで隠せるが、
  signatureが変わった helperはexact claimを更新する必要がある。
- accidental public declarationが先に生成されると、後からprivate claimを足すだけでは
  隠せない。上記の再現手順どおり、public declarationを消す操作が必要だった。
- `StructInvalidField` は従来の error recovery branchをtree上で区別するために残した。
  現在の caller は IDENT/MUL/LPARENだけをfield開始としてloopへ入れるため、このbranchが
  実際に通る頻度は低い。upstream Goも同じloop条件なので、今回はbehavior調査や修正に
  広げていない。

## 検証

repo root で `sh scripts/check-goparser.sh` を実行し、latest `podhmo/gom` main との
同期、`gom fmt`、generated Go 再生成、`gom test ast scanner parser`、
`go test ./...` まで通った。結果は 377 run / 0 failed / 1 skipped。
