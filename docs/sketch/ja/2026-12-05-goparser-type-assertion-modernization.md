# goparser type assertion modernization メモ

2026-12-05。type-switch guard modernization で残していた `x.(type)` の認識を、Go-shaped `ast.TypeAssertExpr.type_ = None` の再解釈から parser-internal な情報へ移した観測。

## 先に洗った valid / invalid case

oracle 上重要なのは、`x.(type)` が Go の type checker では特別扱いでも、parser 上は普通の expression として現れ得ること。今回は次の境界を oracle case へ追加した。

```go
package p
func f() { g(x.(type)) }
```

```go
package p
func f() { y = x.(type) }
```

```go
package p
func f() { switch (x.(type)) { case int: } }
```

```go
package p
func f() { switch v.(type); x { case int: } }
```

```go
package p
func f() { switch x := v.(type); x { case int: } }
```

`switch (x.(type))` が type-switch guard にならないことが特に重要。witness が parentheses を越えて残ると誤って `ast.TypeSwitchStmt` へ落ちる。また、type-switch らしい形が initializer 側へ寄った場合は、従来どおり Go-shaped simple statement へ degrade する必要がある。

invalid 側では、既存の less-common oracle が `switch x = v.(type) { case int: }` の `expected ':=', found '='` を覆っている。今回の実装でもこの diagnostic は変えていない。

## やったこと

- `TypeAssertTypeArg` を導入し、type assertion の引数を `TypeAssertConcreteType ast.Expr` と `TypeAssertTypeKeyword token.Pos` の closed alternative にした。
- `TypeAssertion` を導入し、`x` / `lparen` / `type_arg` / `rparen` を parser-internal な assertion tree として保持するようにした。`type` keyword の位置は Go AST に無いが、内部表現には残る。
- `ParsedExpr` を導入し、expression parser の戻り値に「出力用 `ast.Expr`」と「root が type assertion のときだけの witness」を持たせた。
- `parse_binary_expr` / `parse_unary_expr` / `parse_primary_expr` / `parse_primary_tail` などを `ParsedExpr` へ変え、selector/call/index/unary/binary/parentheses など enclosing node を作る場所では `plain_parsed_expr` で witness を落とすようにした。
- `parse_expr_node` は従来どおり `ast.Expr` を返す boundary に留めた。大半の expression consumer は witness を意識しない。
- `ExprList1` を `ParsedExpr` ベースへ変え、simple statement や switch guard では root witness を見られるようにした。
- `type_switch_assertion_opt` は `ast.ExprTypeAssert` を開いて `type_ = None` を読まなくなった。`ParsedExpr.type_assertion` の `TypeAssertTypeKeyword` だけを type-switch guard として認識する。
- `TypeSwitchAssertion` に `type_pos` を足した。Go-shaped `ast.TypeAssertExpr` へ落とす `type_switch_assertion_expr` では、その位置を捨てて `type_ = None` を作る。
- 追加した5件の valid oracle case は `parseGomFileWithErrors` と stdlib `go/parser` の complete AST 比較を通る。

## 設計の trade-off

今回は full internal expression tree へは踏み込まなかった。理想的には expression 全体を parser-internal sum type にし、Go-shaped AST への変換を最後に寄せる形だが、expression parser の全構成子を二重に持つ broad rewrite になる。今回の目的は `x.(type)` 認識の sentinel 解消だったため、root assertion の witness だけを運ぶ小さめの分離にした。

この形には次の限界がある。

- `ParsedExpr` は `{ expr: ast.Expr, type_assertion: Option TypeAssertion }` なので、「`type_assertion` が `Some` なら `expr` の root は対応する `ast.ExprTypeAssert`」という invariant を型だけでは強制できない。現状は `plain_parsed_expr` と `parse_type_assertion` の2経路だけで作ることで局所的に保っている。
- 出力用 `ast.Expr` は依然として eager に構築している。内部 tree があっても、Go-shaped AST boundary を末端へ完全に移した設計ではない。
- `type_pos` は内部表現に残るが、現行の Go AST output では使い道がない。diagnostic が今後 `type` keyword 位置を必要としたときに初めて効く情報である。
- nested expression として現れた `x.(type)` 自体の内部表現は残らない。root witnessだけを残す設計なので、`g(x.(type))` や `(x.(type))` では普通に enclosing expression へ埋め込まれる。これは type-switch guard 判定には十分だが、expression 全体の domain tree 化ではない。

それでも、root witnessを落とす規則は現在の parser 構造に合っていた。binary/unary/call/selector/index/parentheses が enclosing nodeなら witness を消すだけでよく、`switch (x.(type))` のような non-guard を誤認しない。

## `.gomi` 追従で起きたこと

internal type 側は durable claimで問題なく隠せた。

```gomi
//gom:private type TypeAssertTypeArg
//gom:private type TypeAssertion
//gom:private type ParsedExpr
```

一方、今回は多くの internal `fn` signature が `ast.Expr` から `ParsedExpr` へ変わった。stale exact private claim を持つ状態で次を実行すると、`gom info` は意図どおり W0005 を出し、member を公開 draft へ戻す。

```sh
cd /home/ubuntu/repos/gom-usecases/goparser
../.tmp-latest-gom/gom info -format text parser
```

再現時の警告は11件で、対象は `parse_binary_expr`、`parse_binary_tail`、`parse_binary_tail_count`、`parse_expr_list_tail_loop`、`parse_primary_expr`、`parse_primary_tail`、`parse_primary_tail_count`、`parse_type_assertion`、`parse_unary_expr`、`parse_unary_expr_body`、`type_switch_assertion_opt` だった。例:

```text
warning[W0005]: stale private claim for `parse_binary_expr` — the implementation declaration changed, so the member returned to the draft public surface
```

これは bug ではなく、spec にある fail-open 挙動。対応は、canonical な新 signature を持つ exact private claimへ手で更新することだった。type の durable claim と違って `fn` / `let` に name-only durable claim がないため、この種の internal type refactor では claim drift が必ず出る。今回の範囲では11件なので手動更新で十分だったが、expression tree modernization がさらに広がると noise は増える。ただし `fn` / `let` の durable claim 不採用は podhmo/gom 側で意図的に決まっているので、ここでは compiler bug ではなく運用上の摩擦として記録する。

## 観測した Gom 機能の充足・不足

- 充足: sum type、record、`Option`、field access、exhaustive `match` で type assertion の内部表現と guard 判定を素直に書けた。`TypeAssertTypeKeyword token.Pos` のように keyword 位置だけを持つ alternative を作れるのが今回の核心だった。
- 充足: `parse_expr_node` を boundary として残しつつ、内部では `parse_expr_node_annotated` を使う分離ができた。大多数の call site を変えずに、simple statement / switch だけ witness へアクセスできた。
- 充足: durable `//gom:private type T` は型追加と shape 変化の両方で有効だった。今回の internal type は公開面へ出ていない。
- 摩擦: exact private claimはsignature変更に弱い。W0005があるので公開面へ戻る事故自体は検出できるが、internal refactor後の追従は手動だった。
- 摩擦: `ParsedExpr` の witness invariant は type system だけでは表せない。完全な sum type 化なら表せるが、parser 全 expression の broad rewrite になる。今回は実験上の妥当な中間点だが、「sentinelを使わない modernization」を進めるほど、この2層表現のコストは増えると見ている。
- 摩擦: generated Go を commit する運用では、`.gom` 前方の数行の増減で後続の `//line` がずれ、generated `.go` diff が非常に大きくなる。今回も外見だけの `List.map` 化で generated diff は大きかった。correctness 上の問題ではないが、review noise としては大きい。

## 検証

- 実装commit単体では `gom test parser` が 259 run / 0 failed / 1 skipped を維持した。
- oracle case 追加後は `gom test parser` が 264 run / 0 failed / 1 skipped。
- repo root の `sh scripts/check-goparser.sh` では generated artifact 再生成、`gom test ast scanner parser`、`go test ./...` まで通った。全体では 365 run / 0 failed / 1 skipped。

behavior/diagnostic を変える変更は入れていない。`switch x = v.(type)` の invalid diagnostic、parenthesized guard の non-type-switch 扱い、initializer 側へ type assertion らしい形が来たときの Go-shaped simple statement への degrade は既存 oracle / 追加 oracle で確認した。
