# goparser: BadExpr unparen witness

## 対象

go/deferのerror recoveryでは、upstreamが `ast.Unparen(x)` 後のrootが `BadExpr` かを見て
function call errorの再報告を抑止する。前段のwitness化でもここだけ `ast.ExprBad` の
type switchが残り、parenthesesを外した後の知識としては表現できていなかった。

## 実装

`ParsedExpr` に `bad_unparen: Bool` を追加した。これは「rootがBadExpr」ではなく、
parenthesesを全部外したrootがBadExprならtrueになるwitnessである。

- BadExprを直接作るerror recoveryとbailoutではtrue
- selector、call、binaryなどrootが変わる構築ではfalse
- parenthesesではinnerの `bad_unparen` をそのまま伝播する

`parse_call_stmt` は `is_bad_expr_root x.expr` の代わりに `x.bad_unparen` を見る。
`is_bad_expr_root` は削除した。

oracleへparenthesized bad expressionを追加した。

```go
"package p\nfunc f() { go ( ) }\n"
"package p\nfunc f() { defer (( )) }\n"
```

結果は422 run / 0 failed / 1 skipped。

## 観測

通常modeでは `expected operand` と後続diagnosticが同じ行にあるため、parenthesized bad caseでは
2件目以降がerror suppressionで見えない。したがってこのoracleはvisible diagnosticだけでは
witnessの全効果を区別できない。それでもupstream algorithmが依存するunparen後shapeを
parser-internalに残せることは確認できた。AllErrors相当のmodeまでoracleで比較するなら、
error suppressionの有無を変えたadapter coverageが別途必要である。

witness fieldsが増えるたびに `ParsedExpr` の構築点更新は発生するが、compilerがmissing fieldを
全件指すため、clear/propagate漏れはすぐ見つかった。ここでも必須field + exhaustive typingは
安全側に働いた。

## `.gomi`

`bad_parsed_expr` はexact private claimを追加し、deadになった `is_bad_expr_root` のclaimは削除した。
`ParsedExpr` はdurable private type claimで隠れたままなので、field追加によるpublic surface変化はない。
