# goparser repository migration メモ

2026-12-05。goast実験を `podhmo/gom` の `experiments/goast` から
`podhmo/gom-usecases` の `goparser/` へ移す判断を記録する。

## 背景

実験がcompiler本体repoのstacked PRとして延び続け、main追従・生成物更新・
観測メモの置き場が本体開発と混ざっていた。`podhmo/minigo` と
`podhmo/minigo-usecasefuzz` の分担に倣い、usecase側を別repoへ分ける。

## 方針

- repo名は `gom-usecases`、project名は `goparser`
- latest `podhmo/gom` `main` だけを保証する。古いcompilerとの互換matrixは持たない
- `experiments/goast` の履歴はpath抽出して残し、移行後のheadで `goparser/` へ置く
- `gom guide` が配布する `gom-agent-guide` / `idiomatic-gom` を `.devin/skills` にコピーし、latest toolchainと一緒に更新する
- Go標準libraryは引き続きoracle。言語/compiler/stdlib/Go interopの充足・不足は `docs/sketch/ja` に書く

## 移行時に分かったこと

- generated Goのruntime importは `github.com/podhmo/gom` のpseudo-versionで解決できる
- `gom guide -o .devin/skills` により、使っているcompilerと同じ版のguideをrepoへそのままコピーできる。これはusecase repo側でskillを手保守しなくてよいので便利
- latest-onlyを検査するには、CIで `go get github.com/podhmo/gom@main`、guide copy、`.gom` fmt、generated Go再生成まで行い、checkoutがcleanであることを確認する必要がある
