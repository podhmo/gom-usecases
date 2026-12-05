# goparser: eager `ast.Expr` boundary と channel tree lowering の記録

2026-12-05

## 調査対象

`ParsedExpr.expr` は依然として eager `ast.Expr` である。今回は type assertion、call、channel type、composite literal head、identifier、type parameter extraction が「いつ AST を必要とするか」を洗い、どこまで parser-internal tree へ寄せられるかを確認した。

結論として、現時点で全 expression を parser-internal tree へ移す必要はない。判断に必要な root fact はすでに witness へ分離済みで、残っている eager AST の多くは finished child expression の格納場所にすぎない。ただし channel type reassociation は例外で、upstream Go parser が AST node を mutate して方向を組み替える処理だったため、internal tree だけを組み替えて AST lowering を boundary に寄せる価値があった。

## 判断ごとの必要時点

| 構文 | parser が先に必要とする fact | AST が必要になる時点 | 現状の判断 |
| --- | --- | --- | --- |
| type assertion | root が `x.(type)` か、concrete type か、source positions | type switch guard の分類時。guard でなければ最終 AST まで使わない | `TypeAssertion` witness で十分。`x` と concrete type はすでに finished child なので eager `ast.Expr` でも問題ない |
| call | root call か、parenthesized call か、go/defer boundary の positions / args / ellipsis | `go` / `defer` statement boundary | `ParsedCall` + `CallRoot` / `CallParenthesized` で十分。full expression tree は不要 |
| channel type | direction、nested channel root、send-only chainの終端 | reassociation 完了後 | eager AST は upstream mutation の写し直しになるため、internal tree のまま組み替える方がよい |
| composite literal head | root shape、parenthesized type position、`expr_lev` との組合せ | composite literal boundary で type を入れる時だけ | `CompositeHeadWitness` で十分 |
| identifier | root identifier の identity / position | label、interface method type parameter、type parameter heuristic | `ExprRootIdent` で十分 |
| type parameter extraction | upstream heuristic に必要な compressed shape | `type T[P X]` / array length の分岐時 | `TypeParamShape` のような用途別圧縮 tree が適切。general expression tree ではない |

したがって、全 expression variant をもう1つ作って `ParsedExpr.expr` を遅延化するより、「AST を decode しない」「syntax判断に必要な最小 witness を持つ」「AST lowering を boundary function に集める」という現在の方向が小さい。特に type assertion や call では、内部 tree へ全 child expression を入れ替えても parser の判断は増えず、二重構築だけが増える。

## 今回変えた場所: channel type

channel type だけは事情が違う。upstream `parseUnaryExpr` は `<-` の後ろが channel type だった場合、既に作った `*ast.ChanType` の `Begin` / `Arrow` / `Dir` を書き換え、nested send-only chain を receive-only chain へ re-associate する。従来の goparser も `ChanReassocResult.ast_node` に Go-shaped `ast.ChanType` を作りながら再帰していた。

今回は nested channel value を次の sum type にした。

```gom
type ChanTypeValue =
  | ChanValueExpr ast.Expr
  | ChanValueNested (Ptr ParsedChanType)
```

これにより、従来の `value: ast.Expr` と `value_chan: Option (Ptr ParsedChanType)` の parallel field は消えた。`value_chan = Some` なのに `value` が対応しない arbitrary AST、という状態は表現できない。

`reassoc_chan_tree` は `ParsedChanType` だけを組み替える。nested send-only chain の中では `parsed_chan_type_boundary` を呼ばず、`ChanValueNested` のまま親へ入れる。Go-shaped `ast.ChanType` の構築は `parsed_chan_type_boundary` に集約した。bidirectional channelの `arrow = token.NoPos` もこの boundary だけで作られる。

`parse_chan_type_annotated` は `ParsedExpr.expr` を返す必要があるため、最終的には依然として eager AST を作る。ただし AST 構築は1箇所の boundary を通り、reassociation algorithm 自体は AST node を組み立てなくなった。leaf の ordinary type はまだ `ast.Expr` なので、完全な lazy tree ではない。

## type assertion boundary

同じ方針で type assertion も `type_assertion_boundary` に寄せた。従来は `parse_type_assertion` が Go AST 用の `typ: Option ast.Expr` と internal 用の `TypeAssertTypeArg` を並行して作っていたが、この2つは同じ情報だった。今は `TypeAssertion` を先に作り、`TypeAssertTypeKeyword` から `type_ = None` を作るのは boundary だけである。

`type_switch_assertion_expr` も同じ boundary を使う。type switch guard は `TypeAssertTypeKeyword` を持つ `TypeAssertion` として lowering されるため、`type_ = None` の構築が複数箇所に散らばらなくなった。

これは full lazy expression tree ではない。`TypeAssertion.x` と concrete type は依然として eager `ast.Expr` だが、root shapeと keyword absence の意味は internal type 側に残り、Go AST の nullable representation は boundary に閉じた。

## `.gomi` 観測

`ChanTypeValue` は追加時に先に durable `//gom:private type ChanTypeValue` を置いたため、public type declaration 事故は起きなかった。

一方 `reassoc_recv_result` の signature を変えたため、初回 `gom info` では従来どおり W0005 が出た。

```text
stale private claim for `reassoc_recv_result` — the implementation declaration changed,
so the member returned to the draft public surface
```

draft public surface には新しい signature の `fn reassoc_recv_result` が出た。修理は exact private claim を新 signature へ更新し、public fn declaration block を除去して `gom info` を再実行する通常手順だった。再実行後は warnings 0。

新しい lowercase helper の `parsed_chan_type_boundary` / `parsed_expr_chan_type_value` は private claim として生成された。type assertion側の `type_assertion_boundary` / `type_assertion_type_boundary` も同じである。ここは現行 toolchain の挙動どおりで、手動で public API を隠す必要はなかった。

## oracle coverage

新しい入力 case は追加していない。既存の nested channel valid/invalid oracle がこの経路を直接通る。

- `type C0 <-chan chan int`
- `type C1 <-chan<-chan int`
- `type C2 <-chan<-chan<-chan int`
- `type C3 chan<-chan int`
- `type C4 chan<-chan<-chan int`
- expression context の `(<-chan<-chan int)(ch)` / `(<-(chan int))(ch)`
- send-only chainで終わる invalid recovery
- nested receive-only channelへ入る invalid recovery

`gom test parser` は 345 run / 0 failed / 1 skipped、`go test ./parser` も通った。

## 観測

Gom の sum type + `Ptr` indirection は、Go parserが in-place mutationで書いている構文変形を value-oriented な tree rewrite へ移す用途に向いている。特に今回は `value` と `value_chan` の整合性を人間が守る必要があったが、`ChanTypeValue` にすると compiler が constructor ごとの意味を強制する。

一方で、この種の lowering を進めるほど `ParsedExpr.expr` の eager 構築と internal tree の二重構築は残る。完全に消すには expression だけでなく type grammar 全体の internal tree が必要である。少なくとも現時点では、channel typeのように reassociation/mutation がある場所へ局所的に boundary を寄せる方が、全 expression を一律に遅延化するより cost-benefit がよい。
