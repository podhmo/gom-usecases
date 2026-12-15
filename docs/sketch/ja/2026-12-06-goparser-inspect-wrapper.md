# goparser: `gom inspect` symbol search/reference wrapper prototype

2026-12-06

## 目的

`podhmo/gom#647` の残りprocess改善として、大きな `goparser/parser/parser.gom` でconstructor/type occurrenceからdefinitionへ辿る操作をagentが再利用しやすくする。今回はまず既存 `gom inspect` の出力と不足を観測し、そのうえでwrapperが必要かを判断した。

対象はparser core logicではなくprocess toolingである。core scanner/parser/ast logicには触れていない。

## 既存 `gom inspect` の観測

最新compiler commit `15957dda784860a1f712d38cbc0359da10bff123` の `gom inspect` は次の形である。

```sh
gom inspect hover|peek-def --loc FILE:LINE:COL --json
```

helpにもあるとおり、reference search、rename、workspace searchは対象外である。一方で、正確なoccurrence位置を与えればdefinition jump自体は強い。

### constructor/type occurrenceからdefinitionへは辿れる

`goparser/parser/parser.gom` で確認した例:

- type annotation `ParserState` (`76:23`) は同file `50:1-70:2` のtype definitionへ辿れた
- constructor expression `BailoutNesting` (`83:53`) は同file `33:5-33:19` のconstructor declarationへ辿れた
- cross-package constructor `ast.ExprBad` (`101:7`) は `ast/types.gom:16:5-16:12` へ辿れた
- cross-package type `ast.Spec` (`4009:76`) は `ast/types.gom:65:6-65:10` へ辿れた

JSONには `compile_ok`、hit span、type、symbol kind、definition spanが入る。`parser.gom` は4,251行 / 142KBあるが、位置さえ正確ならagentが欲しいdefinition情報は既に構造化されている。

### 位置指定は brittle

同じ行でも列がずれると意味が変わる。`parser.gom:101` は次の行である。

```gom
ast.ExprBad (Ptr.make (ast.BadExpr { from = s.pos, to = s.pos }))
```

`101:7` はconstructor `ExprBad` へヒットするが、`101:3` はmodule qualifier `ast` へヒットする。agentが肉眼や `rg` 出力から列を計算すると、qualifierとconstructor名のどちらを指すかで結果が変わる。

whitespaceでは `found:false` になる。また宣言名そのものの位置は現行では辿れない。例えば `ParserState` の宣言位置 `50:6`、`BailoutNesting` の宣言位置 `33:5` はどちらも `compile_ok:true` だが `found:false` だった。type annotationやconstructor useからdefinitionへ行く用途には問題ないが、宣言位置を含む全列挙を期待すると件数がずれる。

plain string中の同名文字列もsemantic symbolにはならない。probeでは `"ProbeType plain string"` 内の位置がstring literal nodeとして `found:true` になり、matching symbolを持たなかった。そのためwrapper側で `symbol.name` を確認する必要がある。

## wrapperが必要か

必要と判断した。理由はdefinition jumpそのものが不足しているからではなく、次の組み合わせがagent操作として重いからである。

1. `gom inspect` はexact `FILE:LINE:COL` を要求する
2. workspace symbol search / referencesは対象外である
3. 巨大fileでは `rg` でoccurrenceを探し、列を計算し、qualifierではなくidentifier本体へ位置を合わせる作業が繰り返しになる
4. `ParserState` 級の記録型は `parser.gom` だけで174 lexical occurrenceあり、手作業では実用的でない

一方で、compilerへ semantic workspace searchを実装するのはupstream `podhmo/gom` 側の大きな機能になる。gom-usecases側では、lexical occurrenceを集めて `gom inspect` へsemantic判断を委ねる小さいwrapperで十分に価値がある。

## 追加したprototype

`goparser/cmd/goparser-inspect` を追加した。process toolingなのでGoで書いている。

```sh
cd goparser
go run ./cmd/goparser-inspect -gom ../.tmp-latest-gom/gom -root . refs parser/parser.gom TypeParamShape
go run ./cmd/goparser-inspect -gom ../.tmp-latest-gom/gom -root . defs parser/parser.gom ExprBad
```

- `refs`: lexical occurrenceを集め、各位置へ `gom inspect peek-def` を実行し、requested symbolと同じ `symbol.name` を持つhitだけを出す
- `defs`: `refs` と同じ検査結果からdefinition spanをdedupeして出す
- `-format json`: machine-readable output
- `-max`: inspectするlexical occurrenceの上限。default 32、`0` で無制限
- `-jobs`: `gom inspect` 呼び出しの並列数。default 4
- `-timeout`: 全体timeout。default 30秒

実装上、occurrence探索はlexer風の軽いscannerであり、semanticなreference検索ではない。line/block comment中は候補から外す。string literal中の文字列はlexical candidateとして残すが、plain string位置は `gom inspect` がmatching symbolを返さないため最終結果から落ちる。commentsを候補から外すのはcompile呼び出し数を減らすためであり、stringを残すのはinterpolation内の式を取りこぼしすぎないためのprototype判断である。

## 使用例と観測

`TypeParamShape` に対する `refs` は次の形になった。

```text
parser/parser.gom:652:16 type TypeParamShape -> parser/parser.gom:671:1 type=TypeParamShape
...
summary: lexical=7 inspected=7 matched=6 truncated=false compile_ok=true
```

7個のlexical occurrenceのうち1個はtype declaration自身なのでmatchedから外れ、6個のuseがdefinition `parser/parser.gom:671:1` へ辿れた。

`ExprBad` に対する `defs` は次の形になった。

```text
ast/types.gom:16:5 ctor ExprBad hits=16 type=Ptr github.com/podhmo/gom-usecases/goparser/ast.BadExpr -> github.com/podhmo/gom-usecases/goparser/ast.Expr
summary: lexical=16 inspected=16 matched=16 truncated=false compile_ok=true
```

cross-package constructorでもdefinitionが `ast/types.gom` へ正規化されて出る。

`ParserState` に対して `-max 0 defs` を実行したところ、`lexical=174 inspected=174 matched=173` となり、definitionは `parser/parser.gom:50:1` 1件だけだった。手元の環境では `go run` 込みで約6.3秒だった。default `-jobs 4` でcompiler processを並列起動するため、巨大fileの全件探索は無料ではない。日常的には対象fileや `-max` を絞り、全件が必要な場合だけ `-max 0` を使う。

## 限界

- これはcompiler-awareなworkspace reference searchではない。候補列挙はlexicalで、semantic判断は各点の `gom inspect` に委ねるwrapperである
- declaration名そのものは現行 `gom inspect` が `found:false` を返すため、matched/hitsには原則含まれない
- 同名symbolが複数packageにある場合、wrapperはrequested bare nameだけを見る。`defs` outputのdefinition fileを見て区別する必要がある
- `gom inspect` をoccurrenceごとに起動するため、全件探索はcompiler起動コストを払う。upstream側にbatch inspectやworkspace symbol searchが入れば、このwrapperの内部実装または存在意義は置き換わり得る
- string/commentの扱いはprototypeの近似である。semanticなfalse positiveは最終的に `gom inspect` 側で落ちるが、lexical count自体は正確なreference数ではない

## Gom言語/compiler/stdlibへの観測

`gom inspect` のdefinition jumpは、type occurrence、constructor pattern/expression、cross-package constructor/typeに対して既に有用だった。不足しているのはjump精度ではなく、occurrenceをagentが見つける入口とreference/workspace searchである。

今回観測したcompiler側の改善候補は次である。

1. declaration名位置でもdefinition自身を返す
2. 複数位置を1 processで検査するbatch mode
3. workspace symbol search / references

ただしこれらはupstream `podhmo/gom` の別判断であり、今回はgom-usecases側wrapperで運用を先に軽くした。core parser/scanner/ast logicの不足やbugは観測されなかった。

## 検証

個別検証は次を実行した。

```sh
cd goparser
go test ./cmd/goparser-inspect
go run ./cmd/goparser-inspect -gom ../.tmp-latest-gom/gom -root . refs parser/parser.gom TypeParamShape
go run ./cmd/goparser-inspect -gom ../.tmp-latest-gom/gom -root . defs parser/parser.gom ExprBad
go run ./cmd/goparser-inspect -gom ../.tmp-latest-gom/gom -root . -max 0 defs parser/parser.gom ParserState
go run ./cmd/goparser-inspect -gom ../.tmp-latest-gom/gom -root . -format json -max 2 refs parser/parser.gom ParserState
```

`go test ./cmd/goparser-inspect` はpassed。text/json両方の出力、cross-package definition、truncation summary、無制限探索を確認した。

最終検証はrepo rootで `sh scripts/check-goparser.sh` を実行した。upstream compiler commitは `15957dda784860a1f712d38cbc0359da10bff123`、runtime pseudo-versionは `v0.0.0-20261205210035-15957dda7848` だった。結果は `gom test` 836 run / 0 failed / 1 skipped / warnings 0、`go test ./...` passed。scriptによる追加差分はなかった。

## 2026-12-06追記: batch inspect移行

wave99 lane Dでwrapper内部をpackage unitごとのbatch inspectへ移した。`ParserState` 174件ではwall 4.22s→0.45s、result一致を確認した。詳細は[batch移行検証](2026-12-06-goparser-inspect-batch-verify.md)。
