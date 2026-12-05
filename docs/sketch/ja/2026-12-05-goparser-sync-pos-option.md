# goparser: error recovery sync position を Option 化した記録

2026-12-05

## 対象

`advance` の error recovery は、同じ sync position に何度も止まったときに無限 loop にならないよう `sync_pos` / `sync_cnt` を持つ。従来は未設定状態を `token.NoPos` で表していた。

今回は `ParserState.sync_pos` を `Option token.Pos` に変えた。挙動と diagnostic は変えていない。

## 実装上の対応

upstream の sentinel 版は初期値 `NoPos` なので、最初に recovery boundary へ着いた時点で `pos > sync_pos` が真になり、`sync_pos = pos` に更新される。`Option` 版ではこの最初の更新を `None` case として明示した。

2回目以降は従来どおり、

- 同じ position かつ count < 10 なら count を増やす
- より後ろの position なら sync position を進める
- それ以外は token を1つ消費して先へ進む

という分岐を保存した。`None` case を分けたことで、`NoPos` との数値比較に依存しない形になった。

## oracle coverage

新しい case は追加していない。既存の missing comma、missing type、statement/declaration recovery、less-common error recovery の oracle が `advance` を広く通る。今回は sentinel の内部表現だけを変える refactorなので、まずその coverage で behavior preserving を確認した。

## 観測

`ParserState` のような mutable state record でも、field を `Option` に変えるだけで sentinel 初期値の意味を局所化できる。Gom の record update `{ s with ... }` があるため、余分な field copy を書かずに済んだ。

一方で `sync_pos` と `sync_cnt` は本来セットで意味を持つ。`None` のとき count は常に 0 だが、型上は `None, 10` も表現できる。今回は sentinel除去に留めたが、さらに精密化するなら sync state自体を

```gom
type SyncState =
  | SyncUnset
  | SyncAt token.Pos Int
```

のような sum type にする方が自然である。これは type invariant を constructor へ寄せる話なので、今回の変更とは分けて検討する。
