# goparser: podhmo/gom 1589eb7 時点の再確認

2026-12-06

## 対象

先頭 PR が pin していた `podhmo/gom` commit `343144dbe6a669201b63f758d6be46166228085a` と、現在の `origin/main` `1589eb7a7598065bba60bef19a9753ac3d9e22eb` を比較した。差分は 3 commit だった。

- `1353182f` wave96 C: PR test cacheをsame-PRで再利用する
- `8dd5b1f1` feat: repair stale exact private claims on demand
- `1589eb7a` wave96 A: private type参照のpublic draftを抑止する

goparser に直接関係するのは `.gomi` の private claim まわりである。PR test cache は upstream の CI 運用変更であり、gom-usecases 側の parser 動作には影響しない。

## かつての不備・不整合の再確認

### private type を参照する public `.gomi` draft は修正済み

前回と同じ最小再現を使った。

```gom
package sample

type Payload = { value: Int }
type Wrapper = { payload: Payload }
```

事前の `sample.gomi` は次だけを持つ。

```gom
package sample

//gom:private type Payload
```

`1589eb7` で `gom info -o - .` を実行すると、以前のような invalid な public declaration は出ず、次だけが残る。

```gom
package sample

//gom:private type Payload
```

同時に次の warning が出る。

```text
W0007 public type draft for `Wrapper` references private type `Payload` — the declaration was omitted because the interface would not typecheck
```

したがって、かつて生成 `.gomi` 自体が `E0201 undefined type` になる dependency closure 問題は、採用されていた方針どおり「invalid な public declaration を draft へ出さず warning にする」実装へ移った。これは silent suppression ではなく warning で明示されるため、運用上の手動除去も不要になった。

### stale exact private claim の repair assistant は実装済み

前回未実装だった repair assistant は `--repair-private` として入った。stale な exact claimに対して通常の `gom info` は従来どおり W0005 で public surface へ戻す。一方 `gom info --repair-private` は W0005 を出しつつ claim を現在の canonical declaration へ書き換え、member を private のまま保った。

今回の最小再現では、stale な `fn helper (x: Int) -> Int` が `--repair-private` で `//gom:private fn helper (y: Int) -> Int` へ更新され、public declaration は追加されなかった。

### W0006 は維持されている

同じ member に private claim と public declaration を両方持たせると、最新 compiler でも次の W0006 が出ることを確認した。

```text
W0006 contradictory private claim for `Payload` — the explicit public declaration won, so the claim was dropped
```

これは従来どおり explicit public declaration が勝つ。W0007 の suppression とは独立した観測性である。

### generated Go name collision W0602

今回の upstream diff に codegen の collision avoidance 変更は入っていない。goparser 側では既に `make_type_param_call_arg` への rename による source 命名側の回避が入っており、今回の full check でも warnings 0 のままだった。compiler 側で一般対応が入ったわけではない。

### runtime/version resolution

`GOM_MODULE_REF=1589eb7a7598065bba60bef19a9753ac3d9e22eb` を pin した script 実行で、`goparser/go.mod` は `v0.0.0-20261205164252-1589eb7a7598` へ更新された。compiler commit と runtime pseudo-version が揃った。

### embedded guide drift

upstream `skills/gom-agent-guide` / `skills/idiomatic-gom` と repo 側 `.devin/skills` の content 差分はなかった。`gom guide` も差分なしで同期できた。upstream tree には `agents` 追加があるが、`gom guide -o` の配布対象差分ではなかった。

## 検証

repo root で次を実行した。

```sh
GOM_BIN=/tmp/gom-main-1589eb7 GOM_MODULE_REF=1589eb7a7598065bba60bef19a9753ac3d9e22eb sh scripts/check-goparser.sh
```

結果は `gom test` 478 run / 0 failed / 1 skipped / warnings 0、`go test ./...` passed。generated Go と guide に差分はなく、`go.mod` / `go.sum` の runtime pseudo-version更新だけが残った。
