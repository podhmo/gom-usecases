# mygo examples

[mygo](https://mygo.egoist.dev/) を Gom から使う例。`counter/` は最小例、
`todo/` は入力・リスト描画・チェックボックス・集計を含む例です。

Gom 側は UI の構造と状態遷移を書き、mygo の instantiated generic type
（`ui.Signal[T]` / `ui.Memo[T]`）だけを `bridge/` の普通の Go 型に隠しています。
これは最新 gom が generic named type を返す Go 関数や generic method をまだ
import できないための迂回策です。

```sh
go test ./...
go run ./counter
go run ./todo
```

最新 gom で生成物を更新するときは repository root から次を実行します。gom を build する Go toolchain は、mygo の依存を compile する toolchain より古くしないでください（export data version mismatch を避けるため）。

```sh
sh scripts/check-mygo.sh
```
