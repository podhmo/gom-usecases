# goparser: embedded guide syncのupdate mode

2026-12-06

## 目的

`podhmo/gom#647` の残りprocess改善として、embedded guide差分の同期を半自動化した。従来は `gom guide -o .devin/skills` が `exists with different contents` でexit 2になり、利用者がupstream `skills/...` 側を手でcopyしていた。この運用自体は安全側なので残しつつ、差分が出たときに明示コマンドで更新できるようにする。

## 追加したもの

`scripts/check-goparser-sync.sh` に `--update-guides` を追加した。

```sh
sh scripts/check-goparser-sync.sh --update-guides
```

defaultの `sh scripts/check-goparser-sync.sh` は従来どおりread-onlyで、staleならexit 1を返す。`--update-guides` を付けた場合だけ、latest upstream `main` からbuildしたcompilerの `gom guide -o` 出力を使って次の2 directoryを `.devin/skills` へ同期する。

- `gom-agent-guide`
- `idiomatic-gom`

これは `gom guide` 本体のexit 2挙動を変えるものではない。またruntime pseudo-version、generated Go、`.gom` fmtまで更新しない。それらは従来どおり `scripts/check-goparser.sh` の責務である。

## 実際の差分での確認

`.devin/skills/gom-agent-guide/SKILL.md` へ一時的なHTML commentを足し、guide diffがある状態を作って次を実行した。

```text
upstream main: 15957dda784860a1f712d38cbc0359da10bff123
runtime pseudo-version: v0.0.0-20261205210035-15957dda7848 (current)
embedded guides: updating
Files .../.devin/skills/gom-agent-guide/SKILL.md and .../guide/gom-agent-guide/SKILL.md differ
embedded guides: updated
sync status: current
```

exit 0だった。更新後は一時的に足した行が消え、`.devin/skills` に対するgit diffも残らなかった。stale化のための差分はcommitしていない。

## 観測

- update対象をembedded guideだけに限定すると、runtime syncやgenerated artifact再生成を伴うfull syncより小さい操作として使える。
- `--update-guides` はstale検出後にだけ必要な明示操作なので、defaultのread-only checkerや `gom guide -o` の安全側挙動を壊さない。
- copyはupstream source treeの `skills/...` を直接参照するのではなく、latest compilerがembedしている `gom guide -o` 出力を使う。embedded内容とsource layoutがずれた場合でも、実際に配布されるguideを正にできる。
- 現状はsync対象が2 directoryなので単純なcopyで十分である。repo固有の `goparser-dev` はupstream embedded guideではないため対象外である。
- guide差分がない場合は `embedded guides: current` のままで、余分な書き換えは起きない。

## Gom言語/compiler/stdlibへの観測

今回もprocess toolingだけの変更であり、core scanner/parser/ast logicには触れていない。Gom言語機能不足やcompiler bugは新たに観測されなかった。`gom guide` 本体に `--force` / `--update` を足すかどうかはupstream `podhmo/gom` 側の別判断であり、今回はgom-usecases側の明示modeで運用を先に軽くした。

## 検証

個別検証は次を実行した。

```sh
sh -n scripts/check-goparser-sync.sh
sh scripts/check-goparser-sync.sh --help
sh scripts/check-goparser-sync.sh
sh scripts/check-goparser-sync.sh --update-guides
```

`sh scripts/check-goparser-sync.sh` はcurrent / exit 0、`--update-guides` は上記の実差分で更新成功 / exit 0を確認した。

最終検証はrepo rootで `sh scripts/check-goparser.sh` を実行した。upstream compiler commitは `15957dda784860a1f712d38cbc0359da10bff123`、runtime pseudo-versionは `v0.0.0-20261205210035-15957dda7848` だった。結果は `gom test` 836 run / 0 failed / 1 skipped / warnings 0、`go test ./...` passed。scriptによる追加差分はなかった。
