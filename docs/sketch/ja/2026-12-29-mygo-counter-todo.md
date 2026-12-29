# mygo を Gom から動かす（counter / todo）

調査日: 2026-12-29
対象: `mygo/` の `counter` と `todo`

## 環境

- gom: `3743e9de68d045ecfcec475435c4cc7d96f264ac`（2026-12-19 時点の main）
- mygo: `v1.0.0-beta.16`
- 検証: `sh scripts/check-mygo.sh`、最終的に `go test ./...` が counter / todo ともに pass

## うまくいった点

- mygo の普通の Go API はかなり直接呼べた。`ui.Column()` から始まる method chain、variadic の `Style`、ボタン、`Textf`、`ScrollView`、window 生成、アプリの `Run` まで Gom 側に書けた。
- `func()` / `func(T)` の callback は `Go.func0` / `Go.func1` で橋渡しできた。closure capture も counter の increment、todo の row callback で動いた。
- Go struct literal がなくても、`mygo.WindowOptions` は `Ptr.new` + exported field write + `Ptr.get` で作れた。
- `mygo.App.Run()` の lone `error` は `Result Unit GoError` に写像され、`match` で扱えた。
- `ui.Textf` は `Any() any` と `Format` を forward する非 generic wrapper でも reactive に更新された。このため `bridge.IntSignal` / `bridge.IntMemo` を直接 `Textf` の引数に渡せた。
- `ui.NewTester` による headless test は generated Go から普通に実行できた。todo では typing、Enter submit、Add click、checkbox、Delete、残件数表示まで確認できた。

## うまくいかなかった点と迂回策

### 1. Go toolchain のずれが panic になる

手元の `go` が `go1.27.1` で、mygo 側の `go 1.27.3` 指定から dependency の export data が `go1.27.5` 相当になる状況では、gom が診断ではなく panic した。

```text
panic: cannot decode "github.com/egoist/mygo", export data version 5 is greater than maximum supported version 4
```

迂回策: gom 自体も依存パッケージと同じか新しい Go toolchain で build / run する。今回は `GOTOOLCHAIN=go1.27.5` を指定した。

### 2. instantiated generic type を返す constructor が見えない

```text
error[E0501]: Go symbol `github.com/egoist/mygo/ui.NewSignal` is not exposed: result 0: generic named type Signal is not supported yet
error[E0501]: Go symbol `github.com/egoist/mygo/ui.NewMemo` is not exposed: result 0: generic named type Memo is not supported yet
```

`ui.NewSignal` / `ui.NewMemo` を Gom から直接呼べない。`ui.Signal[T]` や `ui.Memo[T]` を import できないので、mygo の reactive state を直接保持できない。

迂回策: `bridge` に非 generic な `IntSignal` / `StringSignal` / `BoolSignal` / `ItemListSignal` / `IntMemo` を作り、内部で instantiated type を保持する。

### 3. generic method が見えない

```text
error[E0501]: Go symbol `github.com/egoist/mygo/ui.Placeholder` is not exposed: parameter v: generic Go types are not supported yet
error[E0501]: Go symbol `github.com/egoist/mygo/ui.Label` is not exposed: parameter v: generic Go types are not supported yet
error[E0501]: Go symbol `github.com/egoist/mygo/ui.Disabled` is not exposed: parameter v: generic Go types are not supported yet
```

`Placeholder` / `Label` / `Disabled` など、型引数を取る method は直接呼べない。

迂回策: 今回使った `Placeholder` と `Label` だけ、`string` に固定した bridge function を用意した。`Disabled` は例から外した。

### 4. `ui.For` は constraint 形状が未対応

slice を直接渡す場合でも次で止まる。

```text
error[E0506]: Go symbol `github.com/egoist/mygo/ui.For` is not exposed: type parameter V: constraint github.com/egoist/mygo/ui.ListValue[T] mixes type parameters into a union
```

迂回策: `bridge.ForItems` 側で concrete type に instantiate した `ui.For` を呼び、key/row callback だけ Gom から渡す。

### 5. `style.Padding` は float32 の variadic があるため見えない

```text
error[E0501]: Go symbol `github.com/egoist/mygo/style.Padding` is not exposed: parameter more: float32 is not supported yet
```

迂回策: 今回は `PaddingX` / `PaddingY` に分解した。bridge で `Attr` を返す helper を書く方法もある。

### 6. integer literal が Go generic constraint に合わない

```text
error[E0508]: type argument `Int` does not satisfy the `github.com/egoist/mygo/style.NumberValue` constraint of `Gap`'s type parameter `V`
```

Go なら untyped constant が `int` に落ちるが、Gom の integer literal は `Int`（`int64`）なので `NumberValue` の `int` union term に合わない。

迂回策: `s.Gap 12.0`、`s.FontSize 48.0` のように float literal を使う。Gom 側から Go の `int` 値を明示する方法は見つけられなかった。

### 7. slice setter に W0501 が出る

`bridge.ItemListSignal.Set(items []*Item)` は slice を保存するだけで in-place mutation しないが、Gom 側からは copied slice を渡す形に見えるため W0501 が出た。

迂回策: ownership transfer が意図どおりであることをコメントに書き、`//gom:allow W0501` を `add_item` / `remove_item` に付けた。関数単位で絞れるので実害は小さい。

## 感想

reactive state と generic API 周りだけ Go bridge に逃がせば、UI 構造・イベント処理・状態遷移・集計ロジックはかなり自然に Gom へ書ける。counter より todo の方が制約が見えやすく、特に `Signal` / `Memo` / `For` は現状だと「mygo 利用者が最初に必要な generic API」なので、gom 側の Go interop 対応価値が高そう。
