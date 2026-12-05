# goparser: identifier root witness

## 対象

`parse_simple_nonassign` はlabel declarationを認めるために `expr_ident_opt` で
Go-shaped `ast.Expr` をdecodeしていた。同じdecodeはinterface element parsingでも、
`T` がmethod type parameter名かtype argumentかを分けるために使われていた。
parserはidentifier expressionを作る時点でroot identifierを知っているので、
これもwitness化できる。

## 実装

`ParsedExpr` にroot-onlyのident witnessを追加した。

```gom
ident: Option (Ptr ast.Ident)
```

identifier operandとarray length parsing開始点だけが `ident_parsed_expr` で
`Some ident` を返す。parentheses、selector、call、index、binaryなどrootが変わる構築では
`None` のままにする。これにより `x:` はlabelになり得るが、`(x):` や `x.y:` はならない、
という既存semanticをAST decodeなしで表せる。

`parse_simple_nonassign` は `xs.first.ident` を見てlabelを認識する。
interface element parsingはtype parameter判定のexpressionを `parse_expr_node_annotated` で受け取り、
`x.ident` を見る。`expr_ident_opt` はdead codeになったため削除した。

behavior/diagnosticは変えていない。既存coverageだけではillegal labelを直接比較していなかったため、
次のinvalid oracleを追加した。

```go
"package p\nfunc f() { x.y: x() }\n"
"package p\nfunc f() { (x): x() }\n"
"package p\nfunc f() { 1: x() }\n"
```

3件ともupstreamどおりcolon位置の `illegal label declaration` となり、408 run / 0 failed / 1 skipped。

## Gom言語面の観測

witnessを増やすと `ParsedExpr` recordの幅が増え、すべての構築点で `ident = None` を明示する必要があった。
今回は構築helperに寄せていたため変更は局所的だった。Gomには `{ r with field = value }` の
record updateがあり、shapeを一部だけ変えるwrapperには使える。ただし新しいfield追加時に
compilerが全literalを指してくれるおかげで、witnessのclear漏れはE0401として早期に見つかった。
「必須field + exhaustive compile error」は、parser-internal witnessを増やす作業ではむしろ安全側に働く。

## `.gomi` / generated artifact

`ParsedExpr` は既存のdurable private type claimで隠れたままなので、field追加による `.gomi` 変更はない。
新しい `ident_parsed_expr` だけexact private claimが必要で、`gom info parser` で追随した。
`expr_ident_opt` のexact claimは削除した。
