# mygo の reactive API を Gom から直接使う

調査日: 2026-12-30
対象: `mygo/` の `counter` と `todo`
元の観測: [2026-12-29-mygo-counter-todo](2026-12-29-mygo-counter-todo.md)、[gom#743](https://github.com/podhmo/gom/issues/743)

## 環境

- gom: `6b15b3b1723e5d98cc34792921972213dacab929` 時点の main（wave110 closeout 後）
- mygo: `v1.0.0-beta.16`
- 検証: `sh scripts/check-mygo.sh`

## 直接書けるようになったもの

wave107 / wave108 / wave110 の対応により、前回 bridge へ逃がしていた reactive state と generic API はほぼ直接書ける。

- counter の状態は `ui.NewSignal 0` で作り、`Update` / `Textf` へそのまま渡せる。
- todo の入力文字列は `Ptr (ui.Signal String)`、item 一覧は `Ptr (ui.Signal (Go.Slice (Ptr bridge.Item)))` として保持できる。
- slice を持つ signal は `ui.NewSignalFunc (Go.nil ()) (Go.nil ())` で作れる。record constructor の期待型から、nil slice と nil equality function の型が決まる。
- 集計値は `ui.NewMemo` を直接使える。`ui.Textf` は direct な `ui.Memo Int` を受けて reactive に更新される。
- `ui.TextInput` の結果へ `.Placeholder`、checkbox や button へ `.Label` を直接呼べる。generated Go では `Placeholder[string]` / `Label[string]` が出る。
- `ui.For` へ `*ui.Signal[[]*bridge.Item]` を直接渡せる。generated Go では `ui.For[*bridge.Item, int64, *ui.Signal[[]*bridge.Item]]` が出る。
- `style.Padding` の `float32` variadic はそのまま呼べる。`s.Padding 16.0 16.0` は `style.Padding[float64](16.0, float32(16.0))` になる。
- raw Go `int` を選ぶ必要がある `style.Gap` では `s.Gap (Go.conv 12 : Go.Int)` が使える。generated Go では `style.Gap[int](int(12))` になる。

## 残った bridge

`bridge/` は method forwarding wrapper ではなく、item model と constructor だけになった。

```go
type Item struct {
    ID    int64
    Title string
    Done  *ui.Signal[bool]
}
```

`Item` を Gom 宣言型へ移すと、Go の型として `ui.For` や signal の type argument へ渡す境界で制約が出やすい。Go struct literal を Gom から直接書けないため、`NewItem` constructor も bridge に残す。目標どおり reactive state の forwarding は消え、薄い model/constructor shim だけになった。

## 残った迂回・注意

- `ui.For` の key callback を `Go.func1 (fn it -> it.ID)` と注釈なしで書くと、adapter conversion 時点で parameter type が未定になり E0510 になる。`fn (it: Ptr bridge.Item) -> it.ID` のように parameter annotation が必要。items signal から推論できると自然だが、現状は明示する。
- row callback は key callback で `T` が確定すれば注釈なしで書ける。
- `Signal.Set` へ `List` から変換した copied slice を渡す所有権移転では、third-party callee に `//gom:slice-nonmutating` を書けないため caller 側 `//gom:allow W0501` が残る。これは意図的な範囲。
- method chain を1行へ畳むと parentheses が増える。実用上は問題ないが、`TextInput` の `Placeholder` → `OnSubmit` → `AutoFocus` → `Style` は読みにくさが残る。

## 感想

前回「最初に必要な generic API」だった `Signal` / `Memo` / `For` が direct に書けるようになり、bridge の役割は大きく減った。特に todo では、状態保持・入力・一覧・checkbox・削除・集計がすべて Gom 側のコードとして読める。残る主な friction は `ui.For` key callback の型注釈で、機能的な blocker ではないが consumer が最初に触れる generic API なので改善価値はありそう。
