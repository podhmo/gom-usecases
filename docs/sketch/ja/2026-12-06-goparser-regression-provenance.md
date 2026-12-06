# goparser: manual regression casesのprovenance audit

2026-12-06

## 目的

`goparser/parser/corpus_test.go` の `TestParserOracleUpstreamRegressionCases` 33件について、upstream `go/parser` test sourceとの対応を1件ずつ確認した。今回はauditのみで、test構造やcore parser logicは変更していない。

確認したupstream sourceは `go1.27.1` の `/usr/local/go/src/go/parser/parser_test.go` である。repo側は `goparser/parser/corpus_test.go:171-289` を対象にした。以下で「byte-identical」は、Go string literalとして評価した後の入力bytesが一致することを意味する。`SkipObjectResolution` はgoparser側では常にskip相当なので、mode差ではなく入力sourceのprovenanceだけを分類した。

## 分類定義

| 分類 | 意味 |
| --- | --- |
| A: byte-identical / table抽出可能 | upstream test内のtableまたはslice literalに独立したstring literalとしてあり、uniformな機械抽出へ移しやすい |
| B: byte-identical / test logic埋め込み | 入力そのものはupstreamとbyte-identicalだが、`ParseFile`引数、test-local const/var、raw stringなどtest logicへ埋め込まれている。個別extractorなら機械抽出可能 |
| C: upstream inputの合成 | upstream testと同じ合成方法だが、複数literalやconst concatから入力を作っている。抽出にはconstant evaluationまたは合成規則の再現が必要 |
| D: repo固有 | directなupstream inputが見つからない、またはupstream inputをrepo側で改変している |

今回の33件ではDはなかった。件数はA 24件、B 8件、C 1件、D 0件だった。

## 1件ずつの対応表

upstream sourceはすべて `src/go/parser/parser_test.go` である。リンクは `go1.27.1` tagへ向けている。

| # | repo case | upstream source | 分類 | 観測 |
| ---: | --- | --- | --- | --- |
| 1 | `incomplete selection at eof` (`corpus_test.go:250`) | [`TestIncompleteSelection`, L523-L557](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L523-L557), input L525 | A | table entryとbyte-identical。upstream assertionはerror文字列とblank `SelectorExpr`形状 |
| 2 | `incomplete selection before decl` (`corpus_test.go:251`) | [`TestIncompleteSelection`, L523-L557](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L523-L557), input L526 | A | table entryとbyte-identical。upstream assertionはerror文字列とblank `SelectorExpr`形状 |
| 3 | `empty statement compact` (`corpus_test.go:252`) | [`TestIssue9979`, L445-L490](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L445-L490), input L448 | A | table entryとbyte-identical。upstream assertionは`EmptyStmt` containmentと`Implicit` |
| 4 | `empty labeled statement` (`corpus_test.go:253`) | [`TestIssue9979`, L445-L490](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L445-L490), input L449 | A | 同上 |
| 5 | `empty labeled semicolon` (`corpus_test.go:254`) | [`TestIssue9979`, L445-L490](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L445-L490), input L450 | A | 同上 |
| 6 | `empty labeled newline` (`corpus_test.go:255`) | [`TestIssue9979`, L445-L490](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L445-L490), input L451 | A | 同上 |
| 7 | `empty labeled newline semicolon` (`corpus_test.go:256`) | [`TestIssue9979`, L445-L490](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L445-L490), input L452 | A | 同上 |
| 8 | `empty statement spaced` (`corpus_test.go:257`) | [`TestIssue9979`, L445-L490](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L445-L490), input L453 | A | 同上 |
| 9 | `empty labeled spaced` (`corpus_test.go:258`) | [`TestIssue9979`, L445-L490](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L445-L490), input L454 | A | 同上 |
| 10 | `empty labeled spaced semicolon` (`corpus_test.go:259`) | [`TestIssue9979`, L445-L490](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L445-L490), input L455 | A | 同上 |
| 11 | `empty labeled spaced newline` (`corpus_test.go:260`) | [`TestIssue9979`, L445-L490](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L445-L490), input L456 | A | 同上 |
| 12 | `empty labeled spaced newline semicolon` (`corpus_test.go:261`) | [`TestIssue9979`, L445-L490](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L445-L490), input L457 | A | 同上 |
| 13 | `comment groups` (`corpus_test.go:262`; input L172-L189) | [`TestCommentGroups`, L313-L359](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L313-L359), input L314-L331 | B | raw string本体はbyte-identicalだが、`ParseFile` callへ直接埋め込まれている。upstream assertionはcomment group text列 |
| 14 | `lead and line field comments` (`corpus_test.go:263`; input L190-L207) | [`TestLeadAndLineComments`, L407-L443](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L407-L443), input L408-L425 | B | raw string本体はbyte-identical。upstream assertionはfield doc/commentに加えて`ast.FileExports`後の状態も見る |
| 15 | `file start end positions` (`corpus_test.go:264`; input L208-L218) | [`TestFileStartEndPos`, L492-L518](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L492-L518), input L493-L503 | B | test-local constとしてbyte-identical。upstream assertionは`FileStart`/`FileEnd`のposition文字列 |
| 16 | `last line comment` (`corpus_test.go:265`) | [`TestLastLineComment`, L559-L572](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L559-L572), input L560-L562 | B | test-local constとしてbyte-identical。upstream assertionは`TypeSpec.Comment`のtext |
| 17 | `range position bare` (`corpus_test.go:266`) | [`TestRangePos`, L741-L769](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L741-L769), input L744 | A | table entryとbyte-identical。upstream assertionは`RangeStmt.Range` offset |
| 18 | `range position assign` (`corpus_test.go:267`) | [`TestRangePos`, L741-L769](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L741-L769), input L745 | A | 同上 |
| 19 | `range position define` (`corpus_test.go:268`) | [`TestRangePos`, L741-L769](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L741-L769), input L746 | A | 同上 |
| 20 | `range position pair assign` (`corpus_test.go:269`) | [`TestRangePos`, L741-L769](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L741-L769), input L747 | A | 同上 |
| 21 | `range position pair define` (`corpus_test.go:270`) | [`TestRangePos`, L741-L769](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L741-L769), input L748 | A | 同上 |
| 22 | `line overflow line only` (`corpus_test.go:271`) | [`TestIssue59180`, L771-L785](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L771-L785), input L774 | A | table entryとbyte-identical。upstream assertionはerrorが返ることとinfinite loopしないこと |
| 23 | `line overflow column` (`corpus_test.go:272`) | [`TestIssue59180`, L771-L785](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L771-L785), input L775 | A | 同上 |
| 24 | `line overflow file` (`corpus_test.go:273`) | [`TestIssue59180`, L771-L785](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L771-L785), input L776 | A | 同上 |
| 25 | `unterminated struct end` (`corpus_test.go:274`) | [`TestIssue57490`, L807-L826](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L807-L826), input L808 | B | test-local varとしてbyte-identical。upstream assertionは`token.File.Offset`がpanicせずfile sizeへclampされることで、complete AST comparisonよりGo token package寄り |
| 26 | `type parameter paren constraint` (`corpus_test.go:275`) | [`TestParseTypeParamsAsParenExpr`, L828-L842](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L828-L842), input L829 | B | test-local constとしてbyte-identical。upstream assertionはtype parameter constraintが`ParenExpr`になること |
| 27 | `empty file` (`corpus_test.go:276`) | [`TestEmptyFileHasValidStartEnd`, L844-L862](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L844-L862), input L850 | A | table entryとbyte-identical。upstream assertionは`Pos`/`FileStart`/`FileEnd`の数値列 |
| 28 | `package keyword only` (`corpus_test.go:277`) | [`TestEmptyFileHasValidStartEnd`, L844-L862](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L844-L862), input L851 | A | 同上 |
| 29 | `package clause no newline` (`corpus_test.go:278`) | [`TestEmptyFileHasValidStartEnd`, L844-L862](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L844-L862), input L852 | A | 同上 |
| 30 | `missing package clause` (`corpus_test.go:279`) | [`TestEmptyFileHasValidStartEnd`, L844-L862](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L844-L862), input L853 | A | 同上 |
| 31 | `comment group with line directive` (`corpus_test.go:280`; input L219-L224) | [`TestCommentGroupWithLineDirective`, L864-L898](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L864-L898), input L865-L870 | B | test-local constとしてbyte-identical。upstream assertionはcomment groupの`Slash`位置とtextを`reflect.DeepEqual`で見る |
| 32 | `both line and lead comments` (`corpus_test.go:281`; input L225-L235) | [`TestBothLineAndLeadComment`, L900-L948](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L900-L948), input L904-L914 | B | test-local constとしてbyte-identical。upstream assertionはline/doc commentのattach先 |
| 33 | `basic literal end with carriage return` (`corpus_test.go:282`; input L236-L244) | [`TestBasicLit_End`, L950-L998](https://github.com/golang/go/blob/go1.27.1/src/go/parser/parser_test.go#L950-L998), input L956-L968 | C | repo側もupstreamと同じく`stringlit`を3箇所へconcatして入力を作る。constant evaluation後はbyte-identicalだが、単純なliteral抽出では再現できない。upstream assertionは`BasicLit.Value`正規化と`ValueEnd`由来のsource extent |

## exact coverage化への示唆

- Aの24件は、upstream table/slice literalから入力だけを機械抽出する方針に最も向く。特に`TestIssue9979`、`TestRangePos`、`TestIssue59180`、`TestEmptyFileHasValidStartEnd`は入力tableが単純である。
- Bの8件も入力はbyte-identicalだが、testごとに埋め込み方が違う。uniform extractorで扱うより、upstream test名とinput spanを対応付けるprovenance tableをmachine-readableにする方が小さい。
- `unterminated struct end`は入力抽出自体は容易だが、upstream本来の断言は`token.File.Offset`のclamp/panic回避であり、parser complete AST oracleへ移すと断言の一部しか写らない。exact coverage化してよいが、upstream testの意図メモは残すべきである。
- `lead and line field comments`も`ast.FileExports`後の状態をupstreamでは見ている。parser oracleへ移せるのはparse直後のcomment attachmentだけである。
- Cの`basic literal end with carriage return`は、constant evaluation付きextractorを作るか、このcaseだけ合成済みinputをprovenance tableへ残すかの判断になる。単純なliteral抽出へ無理に乗せない方がよい。

## Gom言語/compiler/stdlibへの観測

今回はcore scanner/parser/ast logicもprocess toolingも変更していない。新しいGom言語機能不足やcompiler bugは観測されなかった。audit自体はsource readingと分類作業であり、Gom移植の核心をGoへ移す判断はしていない。

## 検証

最終確認としてrepo rootで `sh scripts/check-goparser.sh` を実行した。upstream compiler commitは `93f0ddc2ee4cdde8a64daa562f082362c7d2c05e`、runtime pseudo-versionは `v0.0.0-20261206062113-93f0ddc2ee4c` だった。結果は `gom test` 836 run / 0 failed / 1 skipped / warnings 0、`go test ./...` passed。scriptによる差分はruntime pseudo-version更新だけで、generated Go artifactとembedded guideに差分はなかった。
