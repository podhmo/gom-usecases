# goparser: podhmo/gom 343144db 時点の再確認

2026-12-06

## 対象

先頭 PR が pin していた `podhmo/gom` commit `b01d0faf98c8eea674f285c14a3a33c3016a7e72` と、現在の `origin/main` `343144dbe6a669201b63f758d6be46166228085a` を比較した。差分は 8 commit だった。

- `835b3a0b` wave95 A: fuzz advisoryをmain push+週次scheduleへ絞る
- `fa29a573` wave95 B: build cacheへgenerated line layout fingerprintを入れる
- `6ec60ffa` docs: add private claim operations guide
- `3f7474b4` docs: decide gomi private support direction
- `94a7f13d` docs: observe PR test cache effectiveness
- `217d7205` docs: inventory compile-only go-types candidates
- `8882d4c6` docs: reject race target split after trial
- `343144db` wave95 closeout: round記録とwave96 prompts草案

compiler の実装差分で goparser に直接関係しそうなものは、build cache が semantic token hash に加えて line-layout fingerprint も見るようになった点である。`.gomi` 関連は operations guide と 2 件の decision が追加されたが、decision 自体に「実装なし」と明記されている。

## かつての不備・不整合の再確認

### private type を参照する public `.gomi` draft は未修正

次の implementation を用意した。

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

最新 compiler `343144db` で `gom info -o - .` を実行すると、warning なしに次の draft が出る。

```gom
package sample

//gom:private type Payload

type Wrapper = { payload: Payload }
```

これを `sample.gomi` として `gom check -format text .` に掛けると、生成 interface 自体が次で失敗する。

```text
error[E0201]: undefined type `Payload`
  --> sample.gomi:5:27
```

したがって、public type が private type を参照する dependency closure 問題は最新 main でも再現する。upstream では「invalid な public declaration を draft へ出さず warning で明示修復させる」方針と、exact private claim repair assistant の方針が decision として採用されたが、まだ実装されていない。引き続き internal type を追加する前に durable `//gom:private type T` claim を置く運用が必要である。

### W0006 は維持されている

同じ member に private claim と public declaration を両方持たせると、最新 compiler でも次の W0006 が出ることを確認した。

```text
W0006 contradictory private claim for `Payload` — the explicit public declaration won, so the claim was dropped
```

これは観測性の改善が退行していないことの確認であり、dependency closure 問題の解決ではない。

### generated Go name collision W0602

今回の upstream diff に codegen の collision avoidance 変更は入っていない。goparser 側では既に `make_type_param_call_arg` への rename による source 命名側の回避が入っており、今回の full check でも warnings 0 のままだった。compiler 側で一般対応が入ったわけではない。

### runtime/version resolution

`GOM_MODULE_REF=343144dbe6a669201b63f758d6be46166228085a` を pin した script 実行で、`goparser/go.mod` は `v0.0.0-20261205160536-343144dbe6a6` へ更新された。module proxy の `@main` snapshot へ依存せず、compiler commit と runtime pseudo-version を揃える従来の回避は有効だった。

### embedded guide drift

upstream の `gom-agent-guide` が private claim operations と build cache fingerprint の説明を含むため、最初の `gom guide` は既存 file差分で exit 2 になった。upstream `skills/gom-agent-guide` の対応ファイルを repo 側へ copy して再実行すると同期できた。今回の diff では `idiomatic-gom` の内容差分はなかった。

## 検証

repo root で次を実行した。

```sh
GOM_BIN=/tmp/gom-main-343144db GOM_MODULE_REF=343144dbe6a669201b63f758d6be46166228085a sh scripts/check-goparser.sh
```

結果は `gom test` 469 run / 0 failed / 1 skipped / warnings 0、`go test ./...` passed。type parameter list recovery の behavior fix 後の数値である。
