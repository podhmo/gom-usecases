# goparser: RHS assignment-expression の inRhs 状態不足

2026-12-05

## 観測

upstream Go parser は `parser.inRhs` を持ち、RHS expressionをparseしている間だけ `=` を binary operator `==` として扱う。対応箇所は `tokPrec` で、`inRhs && tok == token.ASSIGN` のとき返す token を `token.EQL` に変える。

この状態は少なくとも次へ伝播する。

- `parseRhs`
- `parseList(true)` 経由の assignment RHS、return values、case expressions、value spec initializers
- array length / type instance args / slice indices / call args
- parenthesized operand
- range expression、send value、go/defer expression
- `ParseExprFrom` 自体

現行の `goparser/parser/parser.gom` にはこの状態がない。`parse_binary_tail_count` は常に `s.tok.Precedence ()` を使い、`token.ASSIGN` は precedenceを持たないため `x = y` をRHS内の equality として再構成しない。

## upstream oracle の最小再現

```go
package p
func f() { x = y = z }
```

Go 1.26 系の `go/parser` では diagnostic は `2:18: expected '==', found '='` だが、AST 自体は `x = (y == z)` になる。`=` の位置に `ast.BinaryExpr` が入り、`Op` は `==` になる。エラーを出しつつAST上は equality へ寄せるのが upstream の fault-tolerant parsing である。

同じ構造は少なくとも次でも起きる。

```go
package p
func f() { f(x = y) }

package p
func f() { return x = y }

package p
func f() { x <- y = z }
```

## なぜ parser-internal state か

これは Go-shaped AST の表現ではなく、binary operator解釈を変える parse context である。upstream は `Bool` だが、gom側で実装するなら `RhsContextOutside` / `RhsContextInside` のような closed sum が向く。`Bool` でも足りるものの、本repoの他の parser state modernizationと同じく、meaninglessな true/false の意味読み替えを避けられる。

実装時は `inRhs` の nested save/restore が必要である。`parseRhs` や `parseList(true)` が outer stateを保存し、parse後に戻す。単純に global true/false を置くだけでは nested RHSや composite literal element のように RHS context を継がない経路を壊す。

また diagnostic の一致には binary loopが `next` ではなく effective operatorに対する `expect` を通る必要がある。upstreamは `ASSIGN` を `EQL` とみなしたうえで `expect(EQL)` するため、`expected '==', found '='` が出る。

## 重要な非対象

composite literal element は upstream でも `parseValue` が `parseExpr` を呼ぶだけで、`parseRhs` ではない。したがって `{x = y}` のような要素では `inRhs` へ入らない。全 expressionを一律 RHS扱いする実装は upstream とずれる。

## 状態

未実装。現状は調査メモのみ。次のbehavior fix候補として oracle case を先に追加し、その後 `RhsContext` を導入するのがよい。
