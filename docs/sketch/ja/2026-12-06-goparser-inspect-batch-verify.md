# goparser inspect wrapperのbatch inspect移行検証

- 日付: 2026-12-06
- 対象: `goparser/cmd/goparser-inspect`、wave99 lane Bの`gom inspect peek-def` repeated `--loc`
- compiler: wave99 lane B/C branchからbuildしたlocal `gom` binary

## 計測

対象は`parser/parser.gom`の`ParserState`全件探索（lexical 174件）で、`-max 0 -format json refs`を使った。

| implementation | wall | user | sys | matched |
| --- | ---: | ---: | ---: | ---: |
| process-per-position (`-jobs 4`) | 4.22s | 16.33s | 5.09s | 174/174 |
| package-unit batch | 0.45s | 0.54s | 0.16s | 174/174 |

before/afterのJSON `results`は174件すべて一致した。`compile_ok=true`も同じだった。

## 実装

wrapperはoccurrenceをpackage unit（同じdirectory）ごとにgroupingし、groupごとに1回の`gom inspect peek-def --loc ... --loc ... --json`を実行する。出力JSON Linesはinput順なので、結果は元のoccurrence順へ戻す。複数package unitがある場合だけ、従来の`-jobs`をgroup単位の並列数として使う。

## 結論

`ParserState`級の全件探索ではbatchで十分で、wallは約9.4倍速かった。compiler nativeなworkspace references/queryは現時点では不要で、wrapper内部置き換えでよい。

## 依存と残件

- このwrapper変更はrepeated `--loc`を持つgom compilerが必要である。wave99 lane Bがmainへ入る前のreleased/main compilerでは動かない
- lexical scanとsemantic filterの責務は変えない。文字列中のcandidateやdeclaration名の扱いも従来どおり`gom inspect`側のhit modelへ従う

## main compilerでの再確認（2026-12-07）

wave99 lane B/Eを含むgom main `f818f9cc`（`github.com/podhmo/gom v0.0.0-20261207015330-f818f9cc0685`）で`sh scripts/check-goparser.sh`を実行し、generated Go・embedded guide・`go.mod`をlatestへ同期した。gom test 836件と`go test ./...`はpassした。

main compilerを使った`ParserState`全件探索でも174/174 matchedで、wallは0.55sだった。batch inspectのruntime dependencyは解消した。
