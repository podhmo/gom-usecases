# goparser performance/resource audit

## 目的と範囲

TODO queue item 3として、Gom実装のparser coreとGo標準ライブラリ `go/parser` の実行時間・allocation・memory使用を小さいbenchmark harnessで比較した。最適化はしない。Gom compiler/codegen/stdlib/Go interopのどこにbottleneckがありそうかを観測する。

比較は3系統ある。

- `stdlib`: `go/parser.ParseFile`。Gom側がobject resolutionを持たないため `SkipObjectResolution|ParseComments` を使い、返された `File.Scope` はnilへ揃える
- `gom-core`: `.gom`実装の `parser.ParseFile` だけ。返り値はGom ASTの `ParseResult`
- `gom-core-adapter`: `gom-core` に加えて、Go側利用境界で必要な `adapter.ToGoNode` による `go/ast` 変換まで行う

`gom-core` と `stdlib` は出力表現が違うため完全に同じ仕事ではない。実利用に近い比較は `gom-core-adapter` と `stdlib` だが、bottleneckの切り分けのためcore単独も測る。FileSet作成と `token.File` 作成は両系統の1回あたりのcostへ含める。

## 再現方法

harnessは `goparser/parser/bench_test.go` にある。入力の再現定義も同じファイルへ埋め込んだ。

```sh
cd /home/ubuntu/repos/gom-usecases/goparser
go test ./parser -run '^$' -bench '^BenchmarkParserResourceComparison' -benchtime=10x -count=2
```

入力:

| input | 再現元 |
| --- | --- |
| `real-go-token` | `$GOROOT/src/go/token/token.go` |
| `real-go-scanner` | `$GOROOT/src/go/scanner/scanner.go` |
| `real-go-parser` | `$GOROOT/src/go/parser/parser.go` |
| `invalid-issue3106` | `$GOROOT/src/go/parser/testdata/issue3106.src` |
| `invalid-commas` | `$GOROOT/src/go/parser/testdata/commas.src` |
| `deep-paren-2048` | `"package main; var x = " + strings.Repeat("(", 2048) + "1" + strings.Repeat(")", 2048) + "\n"` |
| `deep-chan-2048` | `"package main; var x " + strings.Repeat("chan ", 2048) + "int\n"` |

## 結果

環境はこのsession VM、Go 1.27.1、linux/amd64、Intel Xeon 8 vCPU表示。時間は `-benchtime=10x -count=2` の平均で、短時間benchmarkなので数%から十数%の揺れがある。`B/op` と `allocs/op` はほぼ安定していた。時間列の括弧はstdlib比である。

| input | stdlib us | gom-core us | +adapter us | stdlib KiB/op | core KiB/op | +adapter KiB/op | stdlib allocs | core allocs | +adapter allocs |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| real-go-token | 138.5 | 958.3 (6.9x) | 1401.1 (10.1x) | 76.4 | 247.4 (3.24x) | 326.3 (4.27x) | 1899 | 3220 (1.70x) | 6886 (3.63x) |
| real-go-scanner | 530.7 | 4666.3 (8.8x) | 6401.0 (12.1x) | 280.4 | 625.0 (2.23x) | 921.8 (3.29x) | 8049 | 14434 (1.79x) | 28920 (3.59x) |
| real-go-parser | 1933.5 | 15238.0 (7.9x) | 20935.7 (10.8x) | 875.1 | 2054.1 (2.35x) | 2965.3 (3.39x) | 25931 | 45296 (1.75x) | 89382 (3.45x) |
| invalid-issue3106 | 21.1 | 161.5 (7.7x) | 215.6 (10.2x) | 10.3 | 18.2 (1.78x) | 27.4 (2.67x) | 282 | 488 (1.73x) | 934 (3.31x) |
| invalid-commas | 8.9 | 44.7 (5.0x) | 69.4 (7.8x) | 3.9 | 4.8 (1.23x) | 7.3 (1.89x) | 87 | 129 (1.48x) | 251 (2.89x) |
| deep-paren-2048 | 324.4 | 5063.3 (15.6x) | 6970.9 (21.5x) | 69.8 | 65.3 (0.94x) | 162.0 (2.32x) | 2069 | 2073 (1.00x) | 8247 (3.99x) |
| deep-chan-2048 | 238.5 | 3394.7 (14.2x) | 5467.1 (22.9x) | 115.7 | 337.3 (2.92x) | 481.9 (4.17x) | 4117 | 10267 (2.49x) | 18485 (4.49x) |

`B/op` は1回のparseが積むallocation volumeであり、live heapやpeak RSSではない。`runtime.MemStats.HeapAlloc` からAST retained sizeを分離する方法も試したが、GC sweepとbenchmark runtime自身のallocationが混ざり、同じ入力でも符号が変わるほど不安定だった。したがってこのauditではmemory使用の比較可能な指標としてallocation volumeとallocation回数を残し、retained heapの数値は採用しない。これはharness側の未解決の観測不足である。

## profile観測

profile再現例:

```sh
cd /home/ubuntu/repos/gom-usecases/goparser
go test ./parser -run '^$' \
  -bench 'BenchmarkParserResourceComparison/real-go-parser/gom-core$' \
  -benchtime=20x -count=1 \
  -cpuprofile=/tmp/gomcore.cpu -memprofile=/tmp/gomcore.mem
go tool pprof -top /tmp/gomcore.cpu
go tool pprof -peek='rt.Equal' /tmp/gomcore.cpu
```

`real-go-parser`、compiler `93f0ddc2ee4cdde8a64daa562f082362c7d2c05e`、runtime `v0.0.0-20261206062113-93f0ddc2ee4c` での観測:

- `gom-core` のCPU profileで `rt.Equal` はcumulative 14.46%、その下の `reflect.DeepEqual` は12.05%だった。呼び出し元には `parseUnaryExprBody`、`isAssignOp`、`isTypeStart`、`next`、`scanNonComment` などが並ぶ
- 生成済み `goparser/parser/parser.go` には `rt.Equal` が338箇所ある。先頭付近の例は `rt.Equal(t_.Tok, token.COMMENT)` で、`token.Token` のようなGo named type同士の比較がruntime fallbackへ落ちている
- `rt.Equal` の実装は `reflect.DeepEqual` を最初に呼ぶ。Gom runtime側commentでも、named Go typesなどper-type comparatorを持たない値のfallbackと明記されている
- 同じprofileで `scanner.Scan` はcumulative 19.28%、`parser.next` は37.35%、`parser.next0` は30.12%だった。`next`系はscanningを内側へ含むので単純合計はできないが、token取得とscanner state更新が大きなcost centerである
- `gom-core` allocation profileでは `rt.PtrMake` による `ast.Ident` 相当のstruct確保、`consumeCommentGroup`、`parseSimpleStart`、statement/expression loopが見える。`ParseComments`を付けたreal sourceではcomment処理も無視できないallocation源である
- `gom-core-adapter` profileでは `adapter.convertValue` がbenchmark全体のcumulative 26.26%だった。allocation profileでも `adapter.convertValue` 経路が34.92%で、内訳は `reflect.New` 50%、`reflect.Value.Convert` 31.25%、`reflect.MakeSlice` 18.75%だった

## bottleneckの暫定整理

### 1. compiler/codegen: Go named primitive typeのequality fallback

最も明確なcompiler/codegen側の bottleneck候補はequalityである。`token.Token` や `token.Pos` はGo側ではinteger underlying typeのnamed typeだが、生成コードの比較は直接のGo `==` ではなく `rt.Equal` へ落ち、その先で `reflect.DeepEqual` を呼ぶ。parserはtoken比較を至る所で行うため、小さいreflection costがhot pathへ倍増している。

これはGom言語のsemantic問題というより、Go interopでimported named primitive typeへper-type comparatorまたは直接比较を生成できないcompiler/codegen不足に見える。少なくとも `token.Token` / `token.Pos` のようなimmutable scalarではreflection fallbackを避けられる設計候補になる。

### 2. scanner/parser core: token取得とstate更新のconstant factor

`scanner.Scan`、`scanner.next`、`parser.next0` がCPU profile上位にある。Gom coreはstdlibよりallocation回数が1.5-2.5倍、allocation volumeが2-3倍強あり、GC/scanning costも現れる。ただし `deep-paren-2048` では `gom-core` の `B/op` と `allocs/op` がstdlibとほぼ同じなのに時間は15.6倍だった。したがってallocationだけでなく、token比較、immutable state更新、再帰/loopのgenerated code shapeなどのconstant factorが主要因と考えられる。

### 3. Go-shaped boundary: reflection adapterが実利用costを大きくする

`real-go-parser` ではcore単独15.2msに対し、adapter込みは20.9msだった。差分は約5.7msで、Go ASTへ渡す境界が全体時間の約27%を占める。allocationでもcore 2.0MiB/op・45k allocs/opから、adapter込みでは2.9MiB/op・89k allocs/opへ増える。

adapterは意図的にreflection-basedで、idiomatic coreへGo形状を入れないtrade-offだった。ただし実用上の `go/ast` 互換surfaceではこのcostを無視できない。次の設計候補としては、codegen済みconverter、shapeごとの手書き/fast path、またはGo interop boundaryでの中間表現削減がある。今回は最適化しないため観測だけ残す。

### 4. invalid recovery特有のcliffは見えない

`invalid-issue3106` と `invalid-commas` では、error recoveryを含んでもcore 5-8倍、adapter込み8-10倍程度で、valid real corpusと同じ範囲だった。error path特有の急激な劣化よりも、通常parse pathのconstant factorがそのまま効いているように見える。

### 5. deep inputでは表現差とadapter複写が強く出る

`deep-chan-2048` はcore allocation volumeが2.92倍、adapter込みで4.17倍、adapter込み時間は22.9倍だった。`deep-paren-2048` ではcore allocationがstdlibとほぼ同じでもadapter込みallocationは2.32倍、allocsは3.99倍になる。深いASTをGom表現からGo interface表現へ再帰複写するcostが明確に乗る。

## まとめ

- 現状のGom parser coreはreal corpusでstdlibの約7-9倍、Go AST adapter込みでは約10-12倍の実行時間だった
- allocation volumeはcoreで約2.2-3.2倍、adapter込みで約3.3-4.3倍。allocation回数はcoreで約1.7-1.8倍、adapter込みで約3.5倍だった
- 最も具体的なcompiler/codegen改善候補は、Go named primitive type比較を `rt.Equal`/`reflect.DeepEqual` へ落とさないことである
- 最も具体的なinterop改善候補は、reflection-based `adapter.ToGoNode` のcostである。core自体より小さいが、実利用境界では無視できない
- retained heapの比較方法は未確立で、今回のharnessはallocation volumeをmemory pressureの代理指標とする。ここはbenchmark設計側の不足として残す

## 検証

- upstream compiler commit: `93f0ddc2ee4cdde8a64daa562f082362c7d2c05e`
- runtime pseudo-version: `v0.0.0-20261206062113-93f0ddc2ee4c`
- `sh scripts/check-goparser.sh`: pass
- `gom test`: 836 run / 0 failed / 1 skipped
- `go test ./...`: pass
