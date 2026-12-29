# AGENTS.md

Gom のコードを書く・読む・直すときは、まず `.devin/skills/gom-agent-guide` を読むこと。
設計・リファクタ判断では `.devin/skills/idiomatic-gom`、このrepo固有の運用では
`.devin/skills/goparser-dev` を読むこと。

このrepoは latest `podhmo/gom` `main` のみを保証する。変更後は repo root から
`sh scripts/check-goparser.sh` を実行し、guide、generated Go、`go.mod`、format の
差分も含めてcommitする。`mygo/` を変更したときは `sh scripts/check-mygo.sh` も実行する。
