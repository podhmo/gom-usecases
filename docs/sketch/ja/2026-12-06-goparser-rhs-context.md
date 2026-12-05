# goparser: RHS context で erroneous equality を upstream へ揃えた記録

2026-12-06

## 対象

`2026-12-05-goparser-inrhs-gap.md` に記録していた upstream Go parser の `parser.inRhs` 相当を実装した。RHS expression の中では `=` を binary operator `==` として AST 化し、diagnostic では `expected '==', found '='` を出す upstream の fault-tolerant parsing に揃えた。

これは behavior fix であり、見た目だけの整理ではない。

## 内部表現

parser state に closed sum type を追加した。

```gom
type RhsContext =
  | RhsContextOutside
  | RhsContextInside
```

`Bool` ではなく constructor 名を持たせたので、`true` が RHS の内側なのか外側なのかを読み替える必要はない。

中心の配線は次の通りである。

- `parse_rhs_annotated` / `parse_rhs` は現在の context を保存し、`RhsContextInside` にして expression を parse し、元の context へ戻す
- `parse_expr_list1_context` / `parse_expr_list_context` は upstream `parseList(inRhs)` に対応し、RHS list では `RhsContextInside`、simple statement の LHS では `RhsContextOutside` を明示する
- `effective_tok_prec` は inside で `token.ASSIGN` を見たときだけ effective token を `token.EQL` に変える
- binary loop は effective token に対して `expect` を通す。単に `next` するのではなく `expect token.EQL` を通るため、`=` 実際の tokenでも diagnostic は `expected '==', found '='` になる

`parse_rhs` / list context は nested save/restore を行う。outer が inside のとき nested `parse_rhs` から戻っても inside のままになり、outer が outside のときは outside へ戻る。

## upstream との対応

少なくとも次の経路を upstream `go/parser` と照合した。

- array length: `var v [x = y]int`
- array-field-vs-type-instance ambiguity の bracket args
- slice index / index expression: `a[y = z]`、`a[y = z:]`
- call args: `f(x = y)`、`go g(x = y)`、`defer g(x = y)`
- parenthesized operand: `(y = z)`
- assignment RHS: `x = y = z`
- range RHS: `for x = range y = z`
- send value: `x <- y = z`
- return values: `return x = y`
- case expressions: `case y = z:`
- select send/recv RHS: `case x <- y = z`、`case x = y = z`
- value spec initializers: `var x = y = z`
- `ParseExpr` entrypoint: `x = y`

composite literal element の `parse_value` は upstream でも `parseRhs` ではなく `parseExpr` なので、ここでは新しく inside にしない。ただし outer context は upstream と同じく引き継がれる。したがって `var x = []int{y = z}` では initializer RHS の inside が composite literal element へ届く一方、statement expression としての `[]int{y = z}` では LHS 相当の outside から始まる。この両方を oracle case に入れた。

## oracle

`TestParserLessCommonErrorRecovery` に 17 case、`TestParserParseExprModeOracle` に `x = y` を追加した。最初は implementation 前の generated parser で less-common case 59-74 が recovered AST mismatch になることを確認し、その後の実装で全件 pass した。

最終確認は repo root から `sh scripts/check-goparser.sh`。最新 `podhmo/gom` `b01d0faf98c8eea674f285c14a3a33c3016a7e72` を使い、465 run / 0 failed / 1 skipped、warnings 0、`go test ./...` passed。

## upstream main との差分確認

作業開始時の先頭 PR が pin していた runtime/compiler commit は次だった。

- old: `9dd1f151ae538755413a3ea82fc2f264ef923b20` (`v0.0.0-20261205135354-9dd1f151ae53`)
- current `origin/main`: `b01d0faf98c8eea674f285c14a3a33c3016a7e72` (`v0.0.0-20261205151406-b01d0faf98c8`)

差分は 9 commit だった。

- `ac6d96f1 fix: keep unresolved vars out of scope escape captures`
- `11335f0c feat: warn when private claims contradict public declarations`
- `8a3936ae wave94 A: PR CIでtest result cacheを有効化する`
- `157ed4b3 wave94 G: witness widthとprojection costを計測する`
- `79344043 docs: decide fuzz advisory frequency`
- `cac5f329 docs: close generated artifact review noise question`
- `32eddc5b test: typecheck compile-only package output in process`
- `4de0ebf0 ci: add AST race target registry gate`
- `b01d0faf wave94 closeout: round記録とwave95 prompts草案`

このうち goparser で観測済みだった不整合に直接関係するのは `11335f0c` と guide 更新である。`11335f0c` により、同じ member に public declaration と private claim が両方ある input で `gom info` が W0006 を出すようになった。repo内 embedded guide もその説明を含む最新版へ同期した。

## かつての `.gomi` 不整合は一部だけ解消

### 解消した部分: contradictory claim の warning

次のように、同じ type に private claim と public declaration を両方持たせると、最新 compiler は W0006 を出す。

```gom
package demo

//gom:private type Exposed

type Exposed =
  | ExposedHidden Hidden
```

実際の diagnostic は次の形だった。

```text
W0006 contradictory private claim for `Exposed` — the explicit public declaration won, so the claim was dropped
```

これは「private claim が黙って落ちる」問題への検知改善である。`data.declaration` に canonical declaration も入る。

### まだ解消していない部分: private type を参照する public draft

根本の問題、つまり private type を constructor payload に参照する internal sum typeが public draft に出ると、生成 `.gomi` 自体が type check できない問題は最新 main でも再現した。

再現に使った implementation:

```gom
package demo

type Hidden = { value: Int }

type Exposed =
  | ExposedHidden Hidden
```

事前の `demo.gomi`:

```gom
package demo

//gom:private type Hidden
```

この状態で `/tmp/gom-latest info -o demo/demo.gomi demo` を実行すると、warning なしで次が生成される。

```gom
package demo

//gom:private type Hidden

type Exposed =
  | ExposedHidden Hidden
```

この `.gomi` に対する `gom check -format text demo` は次で失敗する。

```text
error[E0201]: undefined type `Hidden`
  --> demo/demo.gomi:6:19
```

したがって W0006 は contradictory claim の観測性を改善したが、public typeが private typeを参照する dependency closure を解決する修正ではない。internal sum typeを追加するときは、引き続き先に durable `//gom:private type T` claimを置く必要がある。

## その他の過去の不整合

- runtime/compiler version ずれ: 既に repo script 側で `GOM_MODULE_REF` pin 済み。今回も `go.mod` が compiler commit `b01d0faf...` の pseudo-version になり、proxy `@main` の古い snapshot へ戻らなかった
- embedded guide drift: upstream の W0006/witness performance guide差分を `.devin/skills` へ同期した。今回は事前に upstream file を copy したため `gom guide` の stale-file exit 2 は出なかった
- generated Go name collision W0602: `make_type_param_call_arg` rename後の今回の検証でも warnings 0 で再発しなかった。upstream compiler側に collision avoidance の新機能が入ったわけではないので、これは source命名側の回避が有効だったという確認である
- scope escape / compile-only / race target registry の upstream commit は、goparserで観測済みだった具体的な不備への直接対応とは確認できなかった。少なくとも今回の full check では新たな failure は出ていない

## 途中で見つかった別の behavior gap

最初に array length oracle として `type T [x = y]int` を追加したが、これは array length の RHS rule を直接試す入力ではなかった。type spec の `[` は upstream が type parameter listとの ambiguity recoveryへ入るため、Go 1.27 oracleでは type parameter list内の `x` と `y` を持つ recovered ASTになり、`missing ',' in parameter list` が出る。

現行 goparser はこの入力で異なる recovered ASTと `missing type constraint` を出した。これは inRhs ではなく type-parameter list recovery側の別 gapなので、今回の scopeには混ぜず、array lengthを直接通る `var v [x = y]int` を oracle caseに使った。`type T [x = y]int` の type parameter recoveryは未実装の別課題として残る。

## うまくいったこと

- upstreamの `Bool` stateを closed sumに写せた。inside/outsideの意味が constructor名に出る
- `expect` を effective tokenへ通すだけで diagnostic位置と文言が oracleに一致した。error path専用の特別処理は要らなかった
- `RhsContextOutside` を simple statement LHSへ明示したことで、function literalなど outer expressionの中にstatementが入っても LHSの `=` をequalityへ誤って寄せない構造になった
- `.gomi` では `RhsContext` を先に durable private type claimへ入れたため、public type declaration事故は起きなかった。新しいhelperも `gom info` が exact private claimとして追従した

## 残る制限

- 今回閉じたのは binary operator解釈の parse contextだけである。expression tree全体を parser-internal treeへ遅延化する話ではない
- `parse_value` が outer contextを引き継ぐのは upstreamどおりだが、 inherited context は型上は区別できない。composite literal elementで新しくRHSへ入らないことはoracleで固定したものの、状態遷移の理由は upstream対応関係を読む必要がある
- `type T [x = y]int` のような type parameter ambiguity recoveryは別 gapとして残る
