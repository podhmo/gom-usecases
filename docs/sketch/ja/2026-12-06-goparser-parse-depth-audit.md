# goparser: parse depth coverage audit

2026-12-06

## upstream test構造

upstream `go/parser/parser_test.go` の `parseDepthTests` は44件である。各caseは `«` と `»` で囲んだ部分を繰り返すformat文字列で、内側にもう1組の `«»` がある場合は左右へ同じ回数だけ展開する。たとえば `«(«1»)»` は `(((...(((1)))...)))` 形になる。

`TestParseDepthLimit` は各caseをsmall/bigの2回parseする。

- big: `n = maxNestLev + 1`、ただし `parseMultiplier` があるcaseはその値で整数除算する。`maxNestLev` は100000
- small: bigより10少ない。周辺構文のdepth差を吸収するためのmargin
- mode: `ParseComments|SkipObjectResolution`
- small期待: errorなし
- big期待: error文字列の末尾が `exceeded max nesting depth`

`parseMultiplier` は1つの繰り返しが複数のparser nodeを作るcaseの補正である。たとえば `slicelit` はUnaryExprとCompositeLitなどを1回の繰り返しで作るため3、`methseq` はSelectorExprとCallExprで2である。

44件のうち17件は `scope` もtrueで、別test `TestScopeDepthLimit` でも使われる。こちらはmode `DeclarationErrors` でobject resolutionを有効にし、`maxScopeDepth = 1000` に対して末尾 `exceeded max scope depth during object resolution` を期待する。object resolutionはgoparser experimentのscope外なので、この后半分は対象外である。ただし同じformatの `TestParseDepthLimit` 側はsyntax parserのcoverageとして監査対象に含めた。

重要な分類として、`parseDepthTests` はshallowな入力をinvalid error recovery caseとして扱っていない。smallはvalid、bigはdepth bailout errorである。したがってここで比較すべきものはerror recoveryの多様なdiagnosticではなく、valid巨大入力とlimit超過時の1個のbailout diagnostic、およびlimit超過後に返るpartial ASTである。

## coverage表

`shallow only` は通常の構文oracleでは浅いvalid入力をcoverしているが、depth limit用に生成した入力やbailout境界はcoverしていないことを意味する。`partial` は同じrecursion familyの深い入力を既存 `TestParserNestingLimit` がcoverしているが、upstream formatそのもの、繰り返し係数、small/big境界はcoverしていないことを意味する。

| # | upstream case | 構造 | parseMultiplier | scope depth対象 | goparser側coverage |
| --- | --- | --- | ---: | --- | --- |
| 1 | `array` | type constructor / array length | 1 | - | exact depth oracle |
| 2 | `slice` | type constructor / slice | 1 | - | shallow only |
| 3 | `struct` | type constructor / nested struct field | 1 | scope 1 | shallow only |
| 4 | `pointer` | type constructor / pointer | 1 | - | shallow only |
| 5 | `func` | type constructor / func result | 1 | scope 1 | shallow only |
| 6 | `chan` | type constructor / chan | 1 | - | shallow only |
| 7 | `chan2` | type constructor / receive chan | 1 | - | shallow only |
| 8 | `interface` | type constructor / nested interface method result | 1 | scope 2 | shallow only |
| 9 | `map` | type constructor / map key/value | 1 | - | shallow only |
| 10 | `slicelit` | composite literal / slice literal element | 3 | - | partial: literal-value depth family |
| 11 | `arraylit` | composite literal / array literal element | 3 | - | partial: literal-value depth family |
| 12 | `structlit` | composite literal / struct literal element | 3 | - | partial: literal-value depth family |
| 13 | `maplit` | composite literal / key-value element | 3 | - | partial: literal-value depth family |
| 14 | `element` | composite literal / bare nested element | 1 | - | partial: literal-value depth family |
| 15 | `dot` | selector chain | 1 | - | partial: primary-tail depth family |
| 16 | `index` | index chain | 1 | - | partial: primary-tail depth family |
| 17 | `slice` | slice chain | 1 | - | partial: primary-tail depth family |
| 18 | `slice3` | three-index slice chain | 1 | - | partial: primary-tail depth family |
| 19 | `dottype` | type assertion chain | 1 | - | partial: primary-tail depth family |
| 20 | `callseq` | call chain | 1 | - | partial: primary-tail depth family |
| 21 | `methseq` | selector+call chain | 2 | - | partial: primary-tail depth family |
| 22 | `binary` | binary operator chain | 1 | - | partial: binary-tail depth family |
| 23 | `binaryparen` | binary operator + parentheses | 2 | - | partial: binary/unary depth family |
| 24 | `unary` | unary operator chain | 1 | - | partial: unary depth family |
| 25 | `addr` | address operator chain | 1 | - | partial: unary depth family |
| 26 | `star` | star expression chain | 1 | - | partial: unary depth family |
| 27 | `recv` | receive expression chain | 1 | - | partial: unary depth family |
| 28 | `call` | nested call argument | 2 | - | partial: unary/primary depth family |
| 29 | `conv` | nested conversion argument | 2 | - | partial: unary/primary depth family |
| 30 | `label` | nested labeled statement | 1 | - | shallow only |
| 31 | `if` | nested if block | 2 | scope 2 | exact depth oracle |
| 32 | `ifelse` | nested else-if chain | 1 | scope 1 | exact depth oracle |
| 33 | `switch` | nested switch case block | 1 | scope 2 | exact depth oracle |
| 34 | `typeswitch` | nested type switch case block | 1 | scope 2 | shallow only |
| 35 | `for0` | nested unconditional for block | 1 | scope 2 | shallow only |
| 36 | `for1` | nested conditional for block | 1 | scope 2 | shallow only |
| 37 | `for3` | nested three-part for block | 1 | scope 2 | shallow only |
| 38 | `forrange0` | nested range for block | 1 | scope 2 | shallow only |
| 39 | `forrange1` | nested one-variable range for block | 1 | scope 2 | shallow only |
| 40 | `forrange2` | nested two-variable range for block | 1 | scope 2 | shallow only |
| 41 | `go` | nested go func literal | 2 | scope 1 | shallow only |
| 42 | `defer` | nested defer func literal | 2 | scope 1 | shallow only |
| 43 | `select` | nested select case block | 1 | scope 1 | shallow only |
| 44 | `block` | nested block statement | 1 | scope 1 | shallow only |

## 最初のgapと対応

監査開始時点では、upstream formatへ対応するexact depth oracleは0件だった。既存 `TestParserNestingLimit` はparentheses、binary chain、selector chain、composite literalの4系列を強くcoverしていたが、upstream tableの最初のcaseである `array` にはtype constructor側のexact generated coverageがなかった。

そこで最初の1件として `array` だけを閉じた。追加したのは `TestParserDepthArrayOracle` で、upstreamと同じ展開規則をGo test側へ写し、`package main; var x «[1]»int` のsmall/big両方についてcomplete `go/ast` deep equalityとerror position/message列を比較する。`.gom` のparser implementationには差分を入れていない。

実行結果、smallはgom/stdlibともerrorなし、bigは両方とも `1:300017: exceeded max nesting depth` となり、partial ASTもdeep equalityで一致した。つまりこれはbehavior fixではなく、coverage gapのclosureである。targeted testは2 subtestsで約2.6秒だった。

## 残coverage判断

残り40件については、upstream format単位では未覆盖のままである。ただしdepth limitの実装上のguard点は大きく分けて次の4系統に集約される。

- `tryIdentOrType`: type constructor recursion。array/slice/struct/pointer/func/chan/interface/map系はここを通る
- `parseLiteralValue` / primary expression tail: composite literal、selector、index、slice、type assertion、call chain
- unary/binary expression recursion: unary operator、receive、binary operator、nested call/conversion/paren
- statement recursion: label、if、switch、for、range、go/defer、select、block

arrayについてはtype constructor recursionがexact oracleで一致した。statement recursion側は `if` / `ifelse` / `switch` がexact oracleで一致した。特に `switch` では `parseStmt` だけがnest guardへ入り、`parseSwitchStmt` / `parseCaseClause` / `parseBlockStmt` 自体はincrementしないことを確認した。`label`、typeswitch、for/range、go/defer、select、blockはまだexact generated-input coverageがない。

full matrixを最初からdynamic実行しなかったのは、1caseでも30万byte級入力と10万node級ASTになるためである。44件×small/bigをcomplete AST比較すると実行時間とmemory pressureが大きく、監査用の最小再現セットとして適さない。今回追加したarrayは、その最小再現セットの最初のpieceである。

## Gom観測

- 今回は `.gom` 実装の変更がなかったため、新しいGom言語/compiler/stdlibの不足は観測されなかった。
- depth入力生成とupstream format展開はGo oracle側のtest helperとして書ける。core logicをGoへ移す必要はなかった。
- complete AST比較は巨大入力でも現状は動くが、full matrixに対しては重い。coverage拡大はcaseごとのcommitに分け、全件を一括で回す前に代表caseを選ぶべきである。
- object resolution depth limitはscope外である。ここを後で扱うならparser syntax depthとは別のexperiment scopeとして決める必要がある。

## 検証

追加直後のtargeted検証:

```sh
cd goparser && go test ./parser -run '^TestParserDepthArrayOracle$' -count=1 -v
```

結果はPASS。最終検証はrepo rootで次を実行した。

```sh
GOM_BIN=/home/ubuntu/repos/gom-usecases/.tmp-latest-gom/gom GOM_MODULE_REF=15957dda784860a1f712d38cbc0359da10bff123 sh scripts/check-goparser.sh
```

upstream compiler commitは `15957dda784860a1f712d38cbc0359da10bff123`、runtime pseudo-versionは `v0.0.0-20261205210035-15957dda7848` である。結果は `gom test` 707 run / 0 failed / 1 skipped / warnings 0、`go test ./...` passed。skipは従来どおり意図的にinvalidなreal corpus fixtureである。今回の追加で `gom test` 側は3件増えたが、`.gom` implementationには差分がない。

## 2026-12-06 continuation

`if` と `ifelse` もexact depth oracleへ追加した。これでupstream format単位のexact coverageは `array` / `if` / `ifelse` の3件、残りは41件である。`if` のdepth係数、small/big入力サイズ、およびstructural diffのperformance観測は `2026-12-06-goparser-if-depth-oracle.md` に記録した。`ifelse` のelse-if chain固有のdepth係数と入力サイズは `2026-12-06-goparser-ifelse-depth-oracle.md` に記録した。
