# goparser: experiment completeness audit

2026-12-06

## upstream sync 確認

`goparser/go.mod` が参照する `podhmo/gom` commit は `15957dda784860a1f712d38cbc0359da10bff123`、runtime pseudo-versionは `v0.0.0-20261205210035-15957dda7848` である。今回確認した `podhmo/gom` `origin/main` も同じ `15957dda784860a1f712d38cbc0359da10bff123` で、差分は0commitだった。

したがって upstream 側に新しく治った不備・不整合はない。既知の状態は前回のままである。

- private typeを参照するinvalid public `.gomi` draft suppression (W0007): 修正済み
- `gom info --repair-private`: 実装済み
- W0006: 維持
- W0602 generated Go name collision: compiler側の一般対応はまだなく、goparser側はsource命名側の回避で warnings 0

## milestone監査

| milestone | 証拠 | 判断 |
| --- | --- | --- |
| 1. dependency inventory | `goparser/STATUS.md` の parser dependency inventory | Done |
| 2. scanner primitives | `scanner/oracle_test.go` のtoken列、error、line directive、real corpus oracle | Done |
| 3. parser grammar/error recovery | `parser/oracle_test.go`、upstream `short_test.go` valid 100件/invalid 66件、`.go2` 15件、`.src` 7件、upstream `parser_test.go` regression 33件、real Go corpus valid 24件 | audited scopeではDone |
| 4. go/parser comparison | reverse adapter経由でcomplete `go/ast` deep equalityとerror position/message列を比較 | Done。当初のpreorder/selected-field要件を包含する |
| 5. mutation/FileSet boundary | FileSet/object resolution/adapter境界のinventory | 完了条件を持たないongoing constraintとして明文化 |

「audited scopeではDone」と書いたのは、upstreamの将来のregression testすべてを恒常的にmirrorすると約束する意味ではないからである。現時点でupstream `short_test.go` のvalid/invalid program、`.go2`、`.src`、選択したreal GOROOT corpusはoracle化済みである。

## 見つかったgapと修正

監査開始時、upstream `go/parser/short_test.go` のvalid/invalid corpusはまとめてoracle化されていなかった。個別には多くのcaseが既存oracleへ入っていたが、corpusとしての網羅性がなかった。これはmilestone 3の証拠不足なので、documentだけで済ませずoracleを追加した。

追加したoracleは upstream `short_test.go` をGo oracle側でparseし、`valids` / `invalids` の文字列literalを抽出する。各programを upstream error testと同じ `DeclarationErrors | AllErrors` でparseし、recovered ASTのcomplete deep equalityとerror position/message列を比較する。

初回実行ではvalid 100件中2件だけが落ちた。

- valid15: `if a[T{42}[0]] {}`
- valid30: `if [T{}.n]int{} {}`

どちらもcontrol clause内で bracket 内にcomposite literalがある形だった。gom parserはbracket内でもcontrol clauseの `exprLev < 0` を引き継いでいたため、`T{42}` や `[T{}.n]int{}` の `{` をcomposite literalとみなさず、valid inputにerrorを出していた。

upstreamでは `parseIndexOrSliceOrInstance` と `parseArrayType` がbracket内のexpressionを読む間だけ `exprLev` をincrementする。goparser側でも `parse_index_or_slice` と `parse_array_type_after_open` で同じinvariantへ揃えた。新しいparser-internal representationは追加していない。修正後はvalid 100/100、invalid 66/66が一致した。

あわせて `.go2` corpusのmodeを `ParseComments` から upstream error testと同じ `DeclarationErrors | AllErrors` へ揃えた。15/15は変更後も一致する。

さらに upstream `parser_test.go` のsyntax regression testから、object resolution / FileSet helper / package filteringに依存しない33件を選んでoracle化した。初回実行では4件だけが落ちた。

- `incomplete selection before decl`: upstreamは`.`の直後にkeywordが来たincomplete selectorで、`_` placeholderを作った後にtokenを1つ消費する。goparserは消費していなかったため、続く`type X int`が独立したdeclarationとして残っていた。upstreamと同じく`RBRACE`以外ではtokenを消費するようにした。
- `line overflow` 3件: scannerがnewlineを読んだとき`token.File.AddLine`だけ更新し、`lineOffset`を更新していなかった。そのためfile先頭以外の`//line` directiveをline directiveとして認識できず、overflow diagnosticsが落ちていた。upstream `Scanner.next`と同じくnewline後のoffsetを`lineOffset`へ入れるようにした。

修正後は33/33がcomplete AST/error列まで一致した。scanner oracleにもfile途中のline directiveとline overflow caseを追加した。

## milestone 5 inventory

`token.FileSet` は `.gom` coreへ入っていない。public `parse_file` / `parse_expr` はcallerが作った `token.File` を受け取る。一方でscannerはposition計算のため `token.File` のline tableを `AddLine` / `AddLineColumnInfo` でmutateする。ここはupstream `go/scanner` の設計上必要な narrow Go interop dependencyであり、FileSet全体やobject resolutionをcoreへ入れることとは分けて判断した。

現在の境界は次のとおりである。

- scanner/parser state mutation: local `Ref` stateへ閉じる
- `token.File` line table: narrow Go interopとしてcoreが利用する
- `token.FileSet` internals、red-black tree、serialization: scope外
- object resolution `Obj` / `Scope` / `Unresolved`: adapterで明示的に落とす
- FileSet-dependent `Print` / `Fprint` / `NewCommentMap` / `SortImports`: `adapter/compat.go`
- `ParseDir`、`Trace`、resolver/object resolution、exact mutable `scanner.Scanner` / `scanner.ErrorList` compatibility: このlayerのscope外

したがってmilestone 5は一度で終わる実装taskではなく、ownership boundaryを崩さないことを確認し続けるconstraintとする。現状のinventoryでは、local `Ref` stateとnarrow `token.File` dependencyを残したまま、FileSet/object-resolution依存はcoreへ入っていない。

## Gom観測

- 今回の修正自体はGom言語側の不足を出さなかった。`expr_level_inc` / `expr_level_dec`、token消費、scannerの`lineOffset`更新はいずれも既存の`Ref` stateで表現できた。
- oracle extractionはcore logicではなくGo oracle adapter/testなので、Goで書く方針に合っている。upstream test sourceを `go/parser` で読むのはmeta的だが、oracle側なので問題ない。
- generated `parser.go` は数行の `.gom` 修正でも `//line` shiftで大きなreview diffになった。今後もbehavior diffとgenerated noiseを分けて読む必要がある。

## STATUS.md更新

`goparser/STATUS.md` の `TODO before calling the experiment complete` を `Experiment completeness audit` へ更新した。milestones 1-4はDone、milestone 5はongoing boundary constraintと明記した。これにより「parser rewriteはoptionalな将来work」という古い文章と、実際のoracle coverageとのずれを解消した。

## 検証

repo rootで次を実行した。

```sh
GOM_BIN=/home/ubuntu/repos/gom-usecases/.tmp-latest-gom/gom GOM_MODULE_REF=15957dda784860a1f712d38cbc0359da10bff123 sh scripts/check-goparser.sh
```

結果は `gom test` 704 run / 0 failed / 1 skipped / warnings 0、`go test ./...` passed。skipは従来どおり意図的にinvalidなreal corpus fixtureである。
