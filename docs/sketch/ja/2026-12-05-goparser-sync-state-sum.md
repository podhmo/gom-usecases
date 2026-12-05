# goparser: error recovery sync state を sum type 化した記録

2026-12-05

## 対象

直前の refactor で `ParserState.sync_pos` は `Option token.Pos` になったが、`sync_pos` と `sync_cnt` はセットで意味を持つため、型上は `None` かつ nonzero count のような状態を表せるままだった。

今回は `SyncState` sum typeを導入し、

```gom
type SyncState =
  | SyncUnset
  | SyncAt token.Pos Int
```

として position と count を1つの constructor にまとめた。挙動と diagnostic は変えていない。

## うまくいったこと

`advance` の recovery logic は `SyncUnset` / `SyncAt` の exhaustive match になった。初期化側でも `sync_pos = None` と `sync_cnt = 0` の2 field を別々に合わせる必要がなくなり、状態の単位がコード上でも1つになった。

これは Gom の sum type が向いている小さな例だった。record field の組として表すより、constructor argumentに invariant を寄せられる。`ParserState` は mutable state を持つが、その内部状態の一部は closed sum で十分表せることが確認できた。

## `.gomi`

`SyncState` は internal type なので durable `//gom:private type SyncState` claim を追加した。今回は public declaration block の除去対象が小さく、whole-line anchorで安全に修復できた。

## oracle coverage

新しい case は追加していない。直前の `Option` 化と同じく、missing comma、missing type、statement/declaration recovery、less-common error recovery の既存 oracle が `advance` を通る。今回は状態表現だけを変える refactorなので、そのcoverageで behavior preserving を確認した。

## 観測

`Option` 化は sentinel除去としては有効だが、複数 field にまたがる invariant までは表せない。Gomでは「presence」と「付随値」を1つの sum constructor にまとめる方が自然で、今回はその典型例だった。大きな parser tree だけでなく、mutable parser stateの小さな状態にも同じ設計が使える。
