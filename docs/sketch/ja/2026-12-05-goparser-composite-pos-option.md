# goparser: composite literal head position を Option 化した記録

2026-12-05

## 対象

`ParsedExpr.composite_head_pos` は、parenthesized type を composite literal head として使ったときの `cannot parenthesize type in composite literal` diagnostic のためだけに存在する。従来は position がない状態を `token.NoPos` で表していた。

今回はこの field を `Option token.Pos` に変え、position absence を parser-internal な型で表した。挙動と diagnostic は変えていない。

## 既存 coverage

新しい oracle case は追加していない。次の invalid case がすでに upstream oracle との比較に入っており、この refactor の対象経路を直接通るためである。

- `var x = (T){A: 1}`
- `var x = ((T)){A: 1}`
- `var x = ([]int){1}`
- `if (struct{A int}){A: 1}.ok { y() }` を含む制御式 case

## うまくいったこと

`ParsedExpr` の全 constructor が `composite_head_pos = None` を明示するようになり、position を持たない初期状態が型に現れた。parenthesized wrapper だけが、unparenthesized type-like head の `expr_pos` から `Some pos` を作る。これにより、sentinel としての `token.NoPos` を読む必要がなくなった。

Gom 側では mandatory record field が有効で、既存 constructor の更新漏れは compile error としてすぐ潰せた。`ParsedExpr` は private type claim 済みなので、内部 field の型変更で `.gomi` の public surface は動かなかった。

## 残る制限

`Option` 化で sentinel は消えたが、型だけ見ると `parenthesized = true` かつ type-like head なのに `composite_head_pos = None` という状態は still representable である。今回の使用側では `None` を no-op にするしかない。

より精密な表現にするなら、parenthesized witness 側が position を必須 field として持つ sum type に寄せる必要がある。ただし現状では composite literal head の分類と parenthesization が別々の用途にも使われているため、この refactor は sentinel除去までに留めた。type をさらに細かくする話と、今回の sentinel除去は混ぜない。

## 観測

Go interop boundary では `token.NoPos` が必要でも、内部 witness の absence は `Option` にできることが改めて確認できた。一方で、単に `token.Pos` を `Option token.Pos` に変えるだけでは invariant の所有者は移らない。Gom の sum type/record で本当に得をするには、今回のような sentinel除去の次に「その値が必ず存在する状態」を constructor 単位で分ける設計が必要になる。
