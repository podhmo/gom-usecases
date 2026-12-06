# goparser: repo blueprint整備

2026-12-06

## 目的

`podhmo/gom#647` の残りprocess改善として、`gom-usecases` でgoparser開発に必要なtoolchain準備を再現可能にする。対象はparser core logicではなくenvironment/process toolingである。

## 追加したもの

`.devin/blueprint.yaml` を追加した。内容は必要最小限の3系統である。

1. `initialize`: Go 1.27.1 toolchainをinstallする。`goparser/go.mod` は `go 1.27` を要求し、latest `podhmo/gom` のbuildにもGo toolchainが必要である
2. `maintenance`: latest `podhmo/gom` `main` のclone/buildと `goparser` module依存のdownloadを行う
3. `knowledge`: full check、read-only sync check、compiler binaryを使う局所checkの入口だけを書く

`initialize` のGo installは `podhmo/diff-highlight` の既存blueprintと同じ形である。latest `gom` 準備には既存 `scripts/lib-latest-gom.sh` の `prepare_latest_gom` を使う。新しいtoolchain準備手順をblueprint専用に分叉させない。

あわせて `prepare_latest_gom` 自体をincrementalにした。従来は毎回 `.tmp-latest-gom/gom-src` を消してcloneし直していたが、maintenanceではcacheを消して入れ直す手順が非推奨である。変更後は既存cloneへ `git fetch --depth 1 origin main` し、`FETCH_HEAD` へdetachしてexactなupstream `main` を指す。fetchやcheckoutに失敗したcorrupt cacheだけを消してcloneし直す。既存cloneがある環境では今回0.92秒で準備できた。

## latest `gom` をどこへ置くか

最初はlatest `gom` 準備を `initialize` へ入れる案だったが、これは不十分である。Devin blueprintでは `initialize` はfull buildやworkspace rebuild時に実行され、differential buildではskipされる。一方 `maintenance` はsnapshot build時に実行される。latest-onlyなこのrepoでは、upstream `main` が進んだあともsnapshot build側でできるだけ追従してほしいので、latest `gom` 準備は `maintenance` が正しい。

ただし重要な限界がある。`maintenance` はsession開始時に自動実行されるものではなく、snapshot build時の準備である。したがってblueprintは「session開始時点のupstream mainに常に正確に追従している」ことまでは保証しない。snapshot build後にupstreamが進んだ場合は古い可能性がある。

このため、exactな最新性の正は従来どおりrepo内scriptである。

- read-only確認: `sh scripts/check-goparser-sync.sh`
- runtime/generated artifact込みの同期と検証: `sh scripts/check-goparser.sh`

blueprintはこれらの初回実行を速くし、Go toolchainやmodule cacheがない環境を避けるための土台である。`.tmp-latest-gom/gom` が存在しても、それだけでlatestとみなさない。

## git-backed blueprintの運用上の注意

`.devin/blueprint.yaml` はreview可能なgit-backed blueprint定義である。Devin docs上、merge後はsync APIまたはUIのSyncでblueprintへ反映し、buildをtriggerする必要がある。GitHub.com repoではAdvanced tabの `Run on every commit to default branch` を有効にするとdefault branchへのpushでsync/buildできる。

つまり、このPRをmergeしただけでは既存sessionのcompilerが即座に変わるわけではない。blueprint更新はapproval/sync/buildが伴う運用なので、差分は必要最小限にしている。

## 入れなかったもの

- `sh scripts/check-goparser.sh` 自体。generated Go、`.gom` fmt、`go.mod` を更新するmutating full checkなのでdependency setupには入れない
- upstream `gom` の固定version。latest-only方針なのでsnapshot build時点の `main` を使う
- session固有のPR作業、test実行、generated artifact再生成

## 検証

今回のsessionで次を確認した。

```sh
curl -sL https://go.dev/dl/go1.27.1.linux-amd64.tar.gz -o /tmp/go.tar.gz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf /tmp/go.tar.gz
sudo ln -sf /usr/local/go/bin/go /usr/local/bin/go
sudo ln -sf /usr/local/go/bin/gofmt /usr/local/bin/gofmt
go version
. scripts/lib-latest-gom.sh && prepare_latest_gom "$PWD" 0
(cd goparser && go mod download)
```

`go version` は `go1.27.1 linux/amd64`、`prepare_latest_gom` はupstream commit `15957dda784860a1f712d38cbc0359da10bff123` をbuildできた。`.devin/blueprint.yaml` はPyYAMLでparseできることを確認した。

最終検証としてrepo rootで `sh scripts/check-goparser.sh` を実行した。upstream compiler commitは `15957dda784860a1f712d38cbc0359da10bff123`、runtime pseudo-versionは `v0.0.0-20261205210035-15957dda7848` で、`gom test` は836 run / 0 failed / 1 skipped / warnings 0、`go test ./...` はpassedだった。scriptによるworking tree差分はなかった。
