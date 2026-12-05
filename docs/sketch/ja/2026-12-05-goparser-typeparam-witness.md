# goparser: type parameter extraction を witness 化した記録

2026-12-05

## 対象

`parse_type_spec_body` は `type T[P X] int` のような宣言で、`[P X]` が type parameter list なのか array length expression なのかを決める。従来は `extractName` / `isTypeElem` が finished `ast.Expr` を再帰的に decode していた。

今回は expression parser 側に `TypeParamShape` witness を追加し、Go parser の heuristic に必要な情報だけを parser-internal tree として保持するようにした。挙動と diagnostic は変えていない。

## 内部表現

`TypeParamShape` は extraction に必要な 4 種類だけを持つ。

- `TypeShapeIdent`: 裸の identifier
- `TypeShapeBinary`: binary operator、左辺の shape、両辺の type element 性
- `TypeShapeCall`: unqualified call の可能性、argument の type element 性、ellipsis presence
- `TypeShapeOther Bool`: extraction には使えないが、type element かどうかだけ分かる式

`TypeShapeBinary` の左辺は `Ptr TypeParamShape` なので、sum type の再帰も explicit indirection で表せた。ここでも `Option (Ptr T)` と同じく、Gom の sum type + Ptr で closed tree を小さく作れることが確認できた。

parenthesized expression は `TypeShapeOther inner_type_elem` に潰す。parentheses 自体は extraction root として扱えない一方、`([]int)` のような type element 性は残す必要があるためである。これは finished AST の `ParenExpr` を decode するより意図が明確になった。

## うまくいったこと

- `extractName` は `ast.Expr` の variant decode ではなく `TypeParamShape` の exhaustive match になった。必要な case が compiler により強制される。
- call argument parser は内部的に `ParsedExpr` を返し、`ParsedCall` boundary では従来どおり `List ast.Expr` へ落とす形にした。witness を取るために call 全体の公開境界を変える必要はなかった。
- `isTypeElem` の AST decode を消しても、array literal / map / struct / func / interface / channel / tilde / parentheses / binary / call の必要 case は constructor 側で局所的に表せた。
- `.gomi` では新しい internal type 群を durable `//gom:private type ...` で隠せた。signature が変わった関数だけ exact claim を更新すればよかった。

## oracle coverage

upstream comment にある heuristic の境界を oracle に追加した。

- `type TPCallElem[P ([]int)] int`
- `type TPCallArr[P (int)] int`
- `type TPStarParenElem[P *([]int)] int`
- `type TPTrailing[P *int,] int`
- `type TPElemUnion[P *int | []string] int`
- `type TPStarUnion[P *int | *string] int`

重要なのは、この heuristic が人間の直感どおりではないことである。例えば Go oracle では `type T[P *int] int` は type parameter list ではなく array type として parse される。一方 `P *[]int` や `P *int,` は type parameter list になる。今回の witness は semantics を改善するのではなく、upstream の syntactic heuristic を正確に保存するためのものである。

## 迂回・制限

- `TypeParamShape` は type parameter extraction 専用の圧縮 tree であり、general expression tree ではない。今後別の構文判断が増えたときに同じ witness を安易に再利用すると、意図しない coupling が生まれる可能性がある。
- witness は全 expression に付くので、type parameter と無関係な式でも shape 構築コストが増える。今回は計測していない。ただし binary/call の shape は既存 expression parse の直線上で作られ、追加の再 parse はない。
- exact private function claim は signature 変更ごとの更新が必要で、今回も 5 件が stale になった。作業自体は `gom info` の警告が正確なため追従できたが、手動更新点であることは変わらない。
- `.gomi` 修復では、前回の部分文字列事故を避けるため whole-line anchor で public declaration block を除去した。この操作は安全に終わったが、generated interface を手で直す必要自体は残っている。

## 観測

Gom の record/sum type は「full AST ではなく、この判断に必要な最小 tree」を表す用途に向いている。特に今回の `TypeShapeOther Bool` のように、構造は捨てて判定済み fact だけを残す constructor があると、parentheses のような境界条件を自然に表せた。

一方で witness field が増えるほど `ParsedExpr` constructor の記述は広がる。今回は central constructor を `parsed_expr_shape` に寄せたため compile error で漏れを潰せたが、個別 constructor が増えると record width の管理自体が次の課題になる。
