# mygo examples

[mygo](https://mygo.egoist.dev/) を Gom から使う例。`counter/` は最小例、
`todo/` は入力・リスト描画・チェックボックス・集計を含む例です。

Gom 側は UI の構造と状態遷移に加えて、mygo の instantiated generic type
（`ui.Signal[T]` / `ui.Memo[T]`）、generic method、`ui.For` を直接使います。
`bridge/` に残るのは Go struct literal を直接書けない境界の item model と
constructor だけです。

```sh
go test ./...
go run ./counter
go run ./todo
```

最新 gom で生成物を更新するときは repository root から次を実行します。gom を build する Go toolchain は、mygo の依存を compile する toolchain より古くしないでください（export data version mismatch を避けるため）。

```sh
sh scripts/check-mygo.sh
```
