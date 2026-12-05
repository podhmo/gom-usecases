# goparser: expression root witness を sum type 化した記録

2026-12-05

## 対象

`ParsedExpr` は root-only witness を parallel field として持っていた。

- `type_assertion: Option TypeAssertion`
- `chan_type: Option (Ptr ParsedChanType)`
- `call: Option CallWitness`
- `ident: Option (Ptr ast.Ident)`
- `bad_unparen: Bool`

これらは同時に成立しない root shape だったが、record 上は `type_assertion` と `call` が両方 `Some` のような状態も表現できた。今回は `ExprRootWitness` sum type を導入し、root witness を1つの constructor 選びに閉じた。挙動と diagnostic は変えていない。

## 内部表現

新しい constructor は次の通りである。

- `ExprRootNone`
- `ExprRootTypeAssertion TypeAssertion`
- `ExprRootChanType (Ptr ParsedChanType)`
- `ExprRootCall CallWitness`
- `ExprRootIdent (Ptr ast.Ident)`
- `ExprRootBadUnparen`

`ParsedExpr` では `expr` / `composite_head` / `type_param_shape` は残し、root-only の排他状態だけを `root_witness` へ移した。`composite_head` と `type_param_shape` は root witness とは独立に必要な fact なので、この sum には入れていない。

parentheses の扱いは `parenthesized_root_witness` に集めた。parentheses は type assertion、channel type、identifier の root 性を消すが、go/defer recovery のために parenthesized call と unparen 後 bad expression の witness だけは残す。従来は複数 field を個別に clear/propagate していたが、今回は constructor 単位で残すものを選ぶ形になった。

利用側は小さい extractor を通る。

- `parsed_expr_type_assertion_opt`
- `parsed_expr_chan_type_opt`
- `parsed_expr_call_opt`
- `parsed_expr_ident_opt`
- `parsed_expr_bad_unparen`

extractor は wildcard arm を使う。新しい root witness が増えたときに、既存の type assertion / channel / call / identifier / bad witness ではないという既定値が変わるわけではないためである。

## oracle coverage

新しい入力 case は追加していない。root witness の consumers は既存 oracle に入っている。

- type switch guard: `x.(type)` / concrete type assertion / initializer
- channel type reassociation: nested directional channel type
- go/defer: parenthesized call、non-call、parenthesized bad expression
- label recognition: valid/invalid label
- interface method type parameter diagnostic
- type parameter extraction: unqualified identifier call shape

最終確認では `gom test ast scanner parser` が 446 run / 0 failed / 1 skipped、`go test ./...` も通った。warning は 0 だった。

## generated Go name collision

同期直後の baseline では W0602 が残っていた。

```text
generated Go name "typeParamCallArg" is taken — "type_param_call_arg" emits "typeParamCallArg1"
```

原因は record type `TypeParamCallArg` と helper function `type_param_call_arg` が同じ generated Go identifier へ行くことだった。compiler が suffix を付けて回避するため compile は通るが、生成 Go の名前が source spelling からずれる。

helper を `make_type_param_call_arg` に rename した。この commit では behavior は変えていない。rename 後は generated Go でも `makeTypeParamCallArg` になり、W0602 は消えた。`.gomi` では exact private claim を `gom info` で追従させた。

## latest runtime resolution の不整合

baseline の `goparser/go.mod` は `v0.0.0-20261205135354-9dd1f151ae53` で、これは確認時点の `podhmo/gom` `origin/main` `9dd1f151ae538755413a3ea82fc2f264ef923b20` と一致していた。ところが従来の `scripts/check-goparser.sh` を実行すると、script は latest main を direct clone して compiler を作る一方、runtime dependency は `go get github.com/podhmo/gom@main` で module proxy 経由解決していた。この時点では proxy の `@main` が古く、`v0.0.0-20261205092952-dc887db5cd1d` へ戻る差分が出た。

つまり、compiler binary は `9dd1f151...`、runtime module は `dc887db5...` という不整合状態になり得た。今回は script 側で clone した compiler commit を `GOM_MODULE_REF` に入れ、

```sh
GOPROXY=direct go get github.com/podhmo/gom@"$GOM_MODULE_REF"
```

で同じ commit の runtime を引くようにした。`GOM_BIN` を外から渡す場合は従来どおり `main` か、`GOM_MODULE_REF` で明示した ref を使う。script 再実行後は `go.mod` / `go.sum` に差分が残らず、少なくとも今回の proxy staleness は再現しなくなった。

これは goparser 自体の bug ではないが、latest-only policy の検査 script が「latest main」とは限らない proxy snapshot を採用する運用上の不整合だった。compiler と runtime を別々の時間軸で解決しないことが重要である。

## `.gomi` 観測

`ExprRootWitness` を追加して最初に `gom info` を実行したとき、durable private type claim がなかったため public draft に次の形で出た。

```gom
type ExprRootWitness =
  | ExprRootNone
  | ExprRootTypeAssertion TypeAssertion
  | ExprRootChanType (Ptr ParsedChanType)
  | ExprRootCall CallWitness
  | ExprRootIdent (Ptr ast.Ident)
  | ExprRootBadUnparen
```

これは過去の `EmbeddedTypeRoot` と同じ問題で、public declaration が private type `TypeAssertion` / `ParsedChanType` / `CallWitness` を参照する。そのままでは生成 `.gomi` が自己完結しない。修理手順は従来どおりだった。

1. `//gom:private type ExprRootWitness` を追加する
2. 生成された public `type ExprRootWitness` block を block 全体で除去する
3. `gom info -o parser/parser.gomi parser` を再実行する

再実行後は warnings 0、public surface に `ExprRootWitness` は出ない。新しく増えた helper function 群は exact private claim として追加された。

ここで確認できたのは、durable type claim があっても初回の draft 生成順序を間違えると同じ破壊的 `.gomi` が出るということではなく、**internal sum type を足した時点で先に durable claim を置かない限り同じ事故が普通に再発する**ということである。`gom info` が warning を出さずに一見正しい interface を生成するため、private type を constructor payload に持つ internal typeほど最初から `//gom:private type T` を書く必要がある。

## うまくいったこと

- mutually exclusive だった witness field を1つの sum constructor に寄せられた。`type_assertion` と `call` が同時に `Some` のような meaningless state は表現できなくなった。
- parentheses で clear/propagate する规则が `parenthesized_root_witness` の exhaustive match になった。何を残すかが constructor 単位で読める。
- `ParsedExpr` の record width が減り、constructor 更新箇所も短くなった。
- compiler の generated name collision warning は、suffix生成に任せず source側の命名で消せた。

## 残る制限

- `ParsedExpr.expr` は依然として eager `ast.Expr` である。今回閉じたのは root-only witness の排他状態であり、expression tree 全体を parser-internal type にする話ではない。
- `TypeAssertion` / `ParsedCall` / `ParsedChanType` の内部にはまだ `ast.Expr` が入る。これらを遅延 boundary 化するには、type/expression 両方の internal tree が必要で、今回のscopeより大きい。
- extractorは `Option` / `Bool` を返すため、consumer側のコード形状は従来と近い。ただし状態空間は constructor で閉じたので、parallel field の組合せを検査する必要はなくなった。
