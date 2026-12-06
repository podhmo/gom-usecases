# goparser: upstream sync checker

2026-12-06

## 目的

`podhmo/gom#647` の残りprocess改善として、latest upstreamとのずれをfull sync前に検出する小さいcheckerを追加した。対象は次の3点である。

1. upstream `podhmo/gom` `main` のcommit
2. `goparser/go.mod` に書かれたruntime pseudo-version
3. `.devin/skills` へコピーされたembedded guideの差分

`scripts/check-goparser.sh` はrepoを更新しながらfull検証するscriptなので、今回のcheckerはread-onlyにした。stale検出だけを行い、repo内のfileは変更しない。

## 追加したもの

### `scripts/lib-latest-gom.sh`

`scripts/check-goparser.sh` にあったlatest `podhmo/gom` のclone/build処理を共通function `prepare_latest_gom` へ移した。既存scriptは従来どおり `GOM_BIN` を再利用できる。sync checker側は `GOM_BIN` を使わず、常にupstream `main` からbuildしたcompilerを使う。

### `scripts/check-goparser-sync.sh`

repo rootから次を実行する。

```sh
sh scripts/check-goparser-sync.sh
```

現行状態では次の出力になり、exit 0だった。

```text
upstream main: 15957dda784860a1f712d38cbc0359da10bff123
runtime pseudo-version: v0.0.0-20261205210035-15957dda7848 (current)
embedded guides: current
sync status: current
```

runtime pseudo-versionの判定は、pseudo-version末尾の12 hex digitsがlatest upstream commitのprefixになっているかを見る。embedded guide判定は、latest upstreamからbuildした `gom guide -o` の出力を一時directoryへ書き、`.devin/skills/gom-agent-guide` と `.devin/skills/idiomatic-gom` を `diff -qr` で比較する。

ずれがある場合はexit 1になる。例えばruntime pseudo-versionのcommit部分だけを一時的に書き換えた場合は次を確認した。

```text
runtime pseudo-version: v0.0.0-20261205210035-000000000000 (stale; upstream is 15957dda784860a1f712d38cbc0359da10bff123)
embedded guides: current
sync status: stale
```

また `.devin/skills/gom-agent-guide/SKILL.md` へ一時的な行を足した場合は次を確認した。

```text
runtime pseudo-version: v0.0.0-20261205210035-15957dda7848 (current)
embedded guides: stale
Files .../SKILL.md and .../guide/gom-agent-guide/SKILL.md differ
sync status: stale
```

どちらの確認も作業後にfileを元へ戻し、stale化のための差分はcommitしていない。

## 観測

- checker自身はrepoを変更しないため、full syncを実行する前の軽いtriagingに使える。
- runtime pseudo-versionがcurrentでもembedded guidesだけstaleになり得る。今回のstale testでもその組み合わせを個別に検出できた。
- guide差分はupstream source treeではなく、latest compilerが実際にembedしている `gom guide -o` 出力を比較する。これによりsource layoutとembedded内容がずれた場合も検出できる。
- clone/buildを毎回行うため完全に無料ではない。ただしfull syncの `gom test` / `go test` よりは軽く、checkerがstaleを返した場合だけfull syncへ進む運用にできる。
- このcheckerはgenerated Go artifactや `.gom` fmt差分まで見ない。それらは従来どおり `scripts/check-goparser.sh` の責務である。

## Gom言語/compiler/stdlibへの観測

今回もprocess toolingだけの変更であり、core scanner/parser/ast logicには触れていない。新しいGom言語機能不足やcompiler bugは観測されなかった。shell scriptの共通化でupstream compiler準備の重複は減ったが、Gom言語側のfitには直接関係しない。

## 検証

個別検証は次を実行した。

```sh
sh -n scripts/check-goparser.sh scripts/lib-latest-gom.sh scripts/check-goparser-sync.sh
sh scripts/check-goparser-sync.sh
```

加えて、runtime pseudo-versionだけをstaleにした一時再現、embedded guideだけをstaleにした一時再現でexit 1と対応するmessageを確認した。いずれも確認後にrevertした。

最終検証はrepo rootで `sh scripts/check-goparser.sh` を実行した。upstream compiler commitは `15957dda784860a1f712d38cbc0359da10bff123`、runtime pseudo-versionは `v0.0.0-20261205210035-15957dda7848` だった。結果は `gom test` 836 run / 0 failed / 1 skipped / warnings 0、`go test ./...` passed。scriptによる追加差分はなかった。
