# goparser: Devin session履歴の分析

2026-12-06

## 目的

`goparser` 関連PRを作成したDevin sessionの履歴を分析し、どこで悩んだか、どの操作が時間を使ったか、次回の作業を速くする道具は何かを整理した。対象は `podhmo/gom` の `gom` compiler/toolchainと、Go標準ライブラリ `go/ast` / `go/parser` / `go/scanner` をoracleに使う `goparser` の作業である。

分析そのものは `gom` / `goparser` の言語実験ではないが、今後の `goparser` 開発を速くするための調査なので `docs/sketch/ja` に記録する。

## 対象PRとsession

| PR | Devin session | theme |
| --- | --- | --- |
| [#29](https://github.com/podhmo/gom-usecases/pull/29) | [session](https://app.devin.ai/sessions/f5a4f44ccf5d44089586a100114516d1) | parser-internal tree/witness modernization |
| [#30](https://github.com/podhmo/gom-usecases/pull/30) | [session](https://app.devin.ai/sessions/570b7a92822c4de09ee019522a19182b) | expression root witness / AST boundary |
| [#32](https://github.com/podhmo/gom-usecases/pull/32) | [session](https://app.devin.ai/sessions/bf91fb2181a548939eb526d003750c33) | RHS context / inRhs |
| [#33](https://github.com/podhmo/gom-usecases/pull/33) | [session](https://app.devin.ai/sessions/1d2e3dd9f31a4005aba618842167fc58) | type parameter / empty index recovery |
| [#34](https://github.com/podhmo/gom-usecases/pull/34) | [session](https://app.devin.ai/sessions/bf186fe32ffd4aaeaaff8e27f884de01) | go2 corpus / type sets |
| [#35](https://github.com/podhmo/gom-usecases/pull/35) | [session](https://app.devin.ai/sessions/02b371699eb345488dda766fb9d0b89e) | completeness audit / regression oracle |

## やったこと

1. 各PR本文に記録されていたDevin session URLを抜き出した。
2. 各sessionのevent履歴をexportし、JSONLへ変換した。
3. shell commandの開始・終了eventを対にして `command_runs` を作り、DuckDBへ入れた。
4. event数、file read/edit、shell実行時間、失敗command、full check実行回数、message timelineを集計した。
5. `gom` 本体の既存tool (`gom explain`, `gom inspect`, `gom dump`, `gom fix`, `gom info --repair-private`) が当時使えたか、実際に使われたかを確認した。
6. `docs/sketch/ja` の既存記録と照合し、どの悩みがupstream `gom` 側の改善へ還流したかを見た。

集計結果の概数は次のとおりである。

- 8,664 events
- 582 shell processes
- 65 user/Devin messages
- full check scriptは28回、shell時間の合計は約573秒
- temporaryなGo oracle debug harnessは少なくとも13個

注意点として、file read/edit数はevent内path出現の近似であり、shell時間はprocess時間である。考えていた時間や出力を読む時間は直接には分からない。分析中に発生した `session_analysis` eventは集計対象から外した。

## 操作量サマリ

| PR | PR作成まで | shell | read/editイベント | `parser.gom` open/edit | full check | 失敗cmd | 主要テーマ |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | --- |
| #29 | 22.9分 | 150 | 67/60 | 約49/32 | 7回 261秒 | 5 | 型名/type instance・witness化 |
| #30 | 13.2分 | 94 | 29/38 | 約18/16 | 6回 66秒 | 1 | root witness/boundary化 |
| #32 | 10.8分 | 64 | 28/15 | 約10/3 | 1回 27秒 | 1 | inRhs/RHS context |
| #33 | 10.8分 | 71 | 27/19 | 約7/4 | 4回 90秒 | 3 | type parameter/error recovery |
| #34 | 7.0分 | 107 | 47/42 | 約13/13 | 5回 90秒 | 3 | go2 corpus/type sets |
| #35 | 10.1分 | 96 | 44/11 | 約17/2 | 5回 39秒 | 3 | completeness audit/regression corpus |

最初のPR作成までの時間は#29の22.9分から#34では7.0分まで短くなっている。resume promptと `docs/sketch/ja` の蓄積は効いている。ただしPRごとの作業内容が違うので単純比較はできない。

## 結論

最大のbottleneckは、単発のcommand失敗ではなく次の3つだった。

### 1. 巨大な `parser.gom` のnavigationと局所invariant把握

`parser.gom` は約4,222行 / 141KBある。6 session合計で `parser.gom` は約111回開かれ、約70回編集された。特に#29/#30のmodernizationでは、internal representationの境界やwitness invariantを追うため、同じfileを繰り返し開いていた。

### 2. Go oracleとのstructural diffが読みにくい

既存testは `reflect.DeepEqual` の失敗後に `%#v` で `ast.File` を出すため、pointer addressを含む巨大な同型表示になり、どこが違うか分かりにくい。#33/#34/#35ではtemporaryなGo test/programを作ってoracle比較していた。#34では `go-cmp` を使うdebug testが有効だったが、caseごとにfile名を書き換える運用だった。

`go/ast` そのもののAPI理解よりも、Go parserが作る `go/ast` の形状とerror recoveryを、Gom側parser-internal invariantへ対応付ける部分が重かった。

### 3. latest `podhmo/gom` への追従・syncの再確認

compiler binaryとruntime moduleのversionズレ、embedded guide drift、`.gomi` private claim、generated Go name collisionが繰り返し確認対象だった。一方で、session中の観測はupstream `gom` 側へ還流している。特に `--repair-private` と W0007 suppressionが入った後、#34以降の `.gomi` 手作業は明らかに減った。

## sessionの種類

### structural modernization系: #29, #30, #32

`parser.gom` の内部表現を変える仕事。悩みどころは、Go parserの状態・分岐をGomのclosed sum type/recordへどう写すか、behaviorを変えずにどこまでparser-internal treeへ寄せるかだった。

この系統にはoracle diffより先に、compiler-aware navigation、reference search、invariant indexが効く。

### oracle recovery/corpus系: #33, #34, #35

upstream `go/parser` のerror recoveryやcorpus挙動へ揃える仕事。悩みどころは、失敗caseのAST/error列のどこが違うかを特定し、upstreamのtoken消費、error cap、expr level invariantへ写すことだった。

この系統には再利用可能なoracle diff CLI、case minimizer、upstream corpus audit toolが効く。

## 具体的な停滞

### `.gomi` private claim / public draft

#29/#30ではinternal sum typeを足すたびに、private typeを参照するpublic draftが出ないよう手順を踏む必要があった。#29だけで11回、#30でも6回 `gom info` 系の再生成を回していた。upstreamで `--repair-private` と W0007 suppressionが入った後は、この手作業が減った。

残る改善余地は、internal type追加時のprivate claim忘れ警告、`.gomi` 差分のpublic/private noise分離である。

### embedded guide sync

`gom guide -o` は既存fileと内容が違うと `exists with different contents` で止まる。#29ではCIとのupstream時点ズレ、#33では最初のfull checkが64.6秒かかった末にこの問題でexit 2になった。latest-only運用では安全だが、利用者が手でupstream guideをcopyする必要がある。

### compiler/runtime version resolution

#30ではcompiler binaryはdirect cloneのlatest mainなのにruntime moduleはmodule proxyの古い `@main` snapshotを引く不整合があった。`GOPROXY=direct go get github.com/podhmo/gom@$GOM_MODULE_REF` で揃える対応は入っているが、各session冒頭でpinned commitと `origin/main` の差分を手作業確認している。

### upstream parser sourceの再読

upstream `parser.go` / `short_test.go` / `parser_test.go` を見る操作は68件あった。shell時間は短いが、長いsnippetがcontextを圧迫する。同じupstream invariantをsession間で再発見している面がある。

case記録ではなく「upstream parser invariant map」として索引化するとよい。候補は `inRhs`、bracket内の `exprLev`、type parameter listのarray/type instance ambiguity、scanner newlineの `lineOffset`、error cap/bailoutである。

## 既存toolの確認

最新 `gom` には次がある。

- `gom explain CODE`: diagnosticの説明と例
- `gom inspect hover|peek-def --loc FILE:LINE:COL --json`: exact-positionのtype/definition jump
- `gom dump -phase=syntax|resolve|check|core|emit`: compiler phase IR
- `gom fix`: safe fixを持つdiagnosticの自動修正
- `gom info --repair-private`: stale exact private claimの修復
- `gom list` / `gom info <stdlib>`: stdlib interfaceの確認

しかし対象6 sessionでは `gom explain` / `gom inspect` / `gom dump` / `gom fix` の直接使用は確認できなかった。`gom info` は使われていた。

`gom inspect` は2026-12-01には導入済みで、2026-12-05時点でも使えた。ただし「正確なline:colを先に知っている必要がある」「references/workspace searchがない」ため、巨大file探索ではまだ使いにくい。

## 加速効果が高そうなもの

優先度順。

1. **`goparser oracle` CLI**
   - temporary debug test/programの乱造を止める。
   - source文字列、file、upstream short/regression caseを指定してparseし、`go-cmp`風のstructural diffとerror列diffを出す。
   - #33/#34/#35型の作業に最も効く。

2. **oracle test failureの `cmp.Diff` 化**
   - `reflect.DeepEqual + %#v` をやめ、AST pathつきの最初の差分とerror列差分を出す。
   - CLIを作らない場合でも効果が高い。

3. **upstream corpus coverage auditor**
   - `short_test.go` / `parser_test.go` / `.src` / `.go2` のcoverageを数え、missing/intentional skipを出す。
   - #35のaudit作業を自動化できる。

4. **upstream sync checker**
   - pinned commitと `podhmo/gom origin/main` の差分、W0007/`--repair-private`などのfeature probe結果、PR本文用Markdown/JSONを出す。
   - shallow cloneのrevision range問題を避けるためGitHub compare APIか適切なfetchが必要。

5. **`gom inspect` のsymbol検索/wrapper**
   - `rg` + exact-position inspectionを組み合わせ、symbol名からdefinition/referenceへ行けるようにする。
   - #29/#30/#32型のstructural modernizationに効く。

6. **guide syncのupdate mode**
   - `gom guide -o ... --force` か `--update`、または `check-goparser.sh` 側の明示sync mode。

7. **`podhmo/gom-usecases` のrepo blueprint**
   - latest-onlyなので固定binaryを配るより、sibling cloneとGo build cacheを温める方向が合っている。

8. **session分析の定型化**
   - PR/session listからevent exportし、DuckDBでfailure/long-running/file hotspot/tool usageを出す手順を再利用する。

## 次回同様の分析をするときのプロンプト

次回も同じ分析をDevinへ頼むなら、次のプロンプトを使うとよい。

```text
<PR URLを列挙>

これらのPRを作成したDevin sessionを抜き出し、セッション履歴を分析してください。
目的は、どこで悩んだか、どの操作が時間を使ったか、次回の作業を速くする道具やskillがあるかを把握することです。

やってほしいこと:
1. 各PR本文または関連メタデータからDevin session URL/IDを抽出する
2. 各sessionのevent履歴をexportし、DuckDBなどで集計できる形式にする
3. shell commandの開始/終了を対にし、実行時間・失敗・繰り返しcommandを集計する
4. file read/editのhotspot、user/Devin message timeline、tool利用状況を集計する
5. 単なる件数だけでなく、作業の種類を分けて分析する
   - structural modernization系
   - oracle/error recovery/corpus系
   - upstream sync/toolchain drift系
6. 分析対象に関係する既存toolが当時利用可能だったか、実際に使われたかを分けて書く
7. セッション観測が後続のupstream修正でどれだけ解消済みかを確認する
8. 最後に、優先度順の高速化案と、次回同様の分析をするときの再利用プロンプトを書く

注意:
- event countやshell時間だけを「悩んだ時間」と混同しないこと
- 分析作業自体が対象sessionへ追加したeventは集計から除外すること
- raw dataとqueryも保存し、再集計できるようにすること
- 結果は日本語で、docs/sketch/jaに置けるMarkdown形式にすること
```

`goparser` 固有の文脈を強めるなら、次を追加するとよい。

```text
対象コードは podhmo/gom の gom compiler/toolchain と、gom-usecases/goparser の go/ast, go/parser, go/scanner 周辺です。特に parser.gom のinternal representation、.gomi private claim、embedded guide sync、Go oracleとのAST/error diffを重点的に見てください。
```

## 所感

1本だけ作るなら **`goparser oracle` CLI** が最有力である。#33/#34/#35で最も繰り返し登場した「ad hocなGo oracle比較」を直接消せる。次にoracle testのdiff改善、3番目にupstream sync checkerを作ると、corpus系作業の悩みどころをかなり削れるはずである。

一方、#29/#30/#32のようなrepresentation変更では、oracle diffよりも大きな `parser.gom` の探索とinvariant把握が重い。こちらは `gom inspect` のsymbol検索やreference search、upstream invariant mapの方が効く。高速化策は1種類ではなく、作業種別ごとに分ける必要がある。
