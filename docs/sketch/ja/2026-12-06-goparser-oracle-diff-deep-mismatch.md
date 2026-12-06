# goparser: deep mismatch時のoracle diff stress確認

2026-12-06

## 目的

`2026-12-06-goparser-depth-oracle-completion.md` に残っていたprocess限界として、深いASTが一致しない場合の `oraclediff.Diff` がboundedかを確認する。対象はparser core logicではなくoracle diagnostics/process toolingである。

## 確認方法

temporary test `internal/oraclediff/tmp_stress_test.go` を一時的に作り、深さを変えた `ast.ParenExpr` chainの最内層 `BasicLit.Value` だけを `"1"` / `"2"` で不一致にして `Diff` を呼んだ。確認後にtemporary fileは削除した。無関係なregressionはcommitしていない。

再現shape:

```go
var x ast.Expr = &ast.BasicLit{ValuePos: token.Pos(1), Kind: token.INT, Value: value}
for i := 0; i < depth; i++ {
    x = &ast.ParenExpr{Lparen: token.Pos(i + 2), X: x, Rparen: token.Pos(i + 3)}
}
diff := oraclediff.Diff(x1, x2)
```

## 結果

修正前:

- depth 1000: `Diff` は25.7ms、5,825 bytes / 121 linesのbounded outputを返した
- depth 10000: `Diff` は779.6ms、5,888 bytes / 121 linesのbounded outputを返した
- depth 100000: `cmp.Diff` がreturnする前に `github.com/google/go-cmp/cmp` のreport formatter内でgoroutine stack overflowになり、test process自体が落ちた

つまり、最終的な文字列は `clampDiff` で120 lines / 8192 bytesへboundedでも、深い不一致ではbounded outputへ到達する前の `cmp.Diff` 生成自体がprocess限界だった。parse-depth oracleのbig caseは100001段なので、これは実際のoracle debuggingで起こりうる問題である。

## 対応

`oraclediff.Diff` は不一致時にも先にreflection depthをiterativeに測るようにした。depthが `maxCmpDiffDepth = 8192` を超える場合は `cmp.Diff` を呼ばず、bounded fallbackを返す。

fallback例:

```text
diff unavailable: nested value depth 200002 exceeds safe cmp diff depth 8192; first mismatch at $….X.X.X.X.X.X.X.X.X.X.X.X.X.Value: string "1" != "2"
```

fallbackはcomplete structural diffではない。かわりにiterativeなfirst mismatch検出で、boundedなpath末尾とprimitiveな差分理由を出す。深い一致AST用のexplicit-stack equalityと同じく、`ast.Object` / `ast.Scope` はobject-resolution compatibility scope外として無視する。

depth 4000では従来どおり `cmp.Diff` を使い、205ms、6,125 bytes / 121 lines、truncation markerつきの出力だった。したがって中程度の深さではstructural diffが残り、go-cmpのrecursive formatterが危険な深さだけfallbackへ切り替わる。

## 残る制約

- `maxCmpDiffDepth` はparser nesting depthではなくreflection traversal depthである。`ast.ParenExpr` chainではほぼAST depthの2倍になる
- fallbackは最初の差分だけで、complete diffではない。詳細が必要ならcaseを小さくして調べる
- wideだが浅い巨大構造では `cmp.Diff` が重くなる可能性は残る。ただし最終outputは従来どおりclampedである
- first mismatch検出はoracle diagnostics用の軽いwalkerであり、Go ASTの全shapeをrichに表示するものではない

## 検証

`go test ./internal/oraclediff -count=1` がpassedした。追加したpermanent testはdepth 100000の不一致でもprocessが落ちず、bounded fallbackがfirst mismatchを示すことを確認する。

最終確認としてrepo rootで `sh scripts/check-goparser.sh` を実行した。upstream compiler commitは `15957dda784860a1f712d38cbc0359da10bff123`、runtime pseudo-versionは `v0.0.0-20261205210035-15957dda7848` で、`gom test` は836 run / 0 failed / 1 skipped / warnings 0、`go test ./...` はpassedだった。scriptによるworking tree差分はなかった。
