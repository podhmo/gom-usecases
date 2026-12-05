# goparser: gom 15957dda sync

2026-12-06

## 差分

PR CIが `podhmo/gom` latest mainとのsyncで落ちた。`1589eb7a7598065bba60bef19a9753ac3d9e22eb` から `15957dda784860a1f712d38cbc0359da10bff123` への差分は1commit `wave96 closeout: round記録とwave97 prompts草案 (#641)` で、compiler implementationの変更はない。変更fileは wave記録、TODO、embedded `gom-agent-guide/references/interface-files.md` だけだった。

runtime pseudo-versionは `v0.0.0-20261205210035-15957dda7848` である。

## 観測

CIでは `go get` がruntimeを `15957dda` へ上げたあと、embedded guide syncが `interface-files.md` の内容差分で exit 2 になった。これは既知の latest-only sync挙動である。upstreamのfileを `.devin/skills` へcopyして再実行すると通った。

guide差分は、今回実使用した `gom info --repair-private` と W0007 のrepair手順を正式に説明するものだった。`1589eb7` で確認したcompiler修正と対応する利用者向け手順がupstreamへ入った、という意味では観測が追いついた。

compiler implementation差分がないため、W0007 suppression、`--repair-private`、W0006、W0602の状態は `1589eb7` の再確認から変わっていない。

## 検証

repo root で次を実行した。

```sh
GOM_BIN=/home/ubuntu/repos/gom-usecases/.tmp-latest-gom/gom GOM_MODULE_REF=15957dda784860a1f712d38cbc0359da10bff123 sh scripts/check-goparser.sh
```

結果は `gom test` 500 run / 0 failed / 1 skipped / warnings 0、`go test ./...` passed。
