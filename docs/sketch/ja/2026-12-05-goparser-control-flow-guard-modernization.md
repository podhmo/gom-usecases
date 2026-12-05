# goparser control-flow guard modernization メモ

2026-12-05。simple statement / select comm clause modernizationに続き、if/for/switchのguard expression抽出で使われていた `make_expr` のfake AST decodeをparser-internal treeからの直接抽出へ置き換えた観測。

## 対象となった制限

simple statement tree化の前は、if条件・for条件・switch tagを次の順で作っていた。

1. simple statement parserが先に Go-shaped `ast.Stmt` を作る
2. `make_expr` が `ast.StmtExprStmt` かどうかをtype switchで調べる
3. expressionなら `.x` を取り出し、assignment/send/incdecなどならerror用に `ast.BadExpr` を作る

これはparser-internalな分岐を一度Go ASTへ落としてからdecodeする構造だった。simple statement treeが入ったあとは、むしろこのround-tripが残りの不整合として見えやすくなった。

## 先に洗った valid / invalid case

既存 valid oracleはif/for/switchの通常expression guardを広く覆っていた。less-common invalid oracleには次が既にあった。

```go
package p
func f() { if x = true { } }
```

```go
package p
func f() { for x = true { } }
```

```go
package p
func f() { switch x = y { case 1: } }
```

```go
package p
func f() { if x: x() { } }
```

assignmentとillegal labelのguard化は既存caseで比較できたが、incdec/sendのposition/end計算は未カバーだったため3件追加した。

```go
package p
func f() { if x++ { } }
```

```go
package p
func f() { if ch <- x { } }
```

```go
package p
func f() { switch x++ { case 1: } }
```

これらは `expected boolean expression, found simple statement` または `expected switch expression, found simple statement` のdiagnosticと、recovered `BadExpr` の範囲をGo parserと比較する。

## やったこと

- `parse_simple_stmt_mode_tree` を追加し、internal `SimpleStatement` を返す入口とGo-shaped `ast.Stmt` を返す入口を分けた。
- `IfHeaderParts` / `ForClassicHeader` は `Option ast.Stmt` ではなく `Option SimpleStatement` を保持する。
- if init / for init / for postは最終的なstatement boundaryでだけ `simple_statement_boundary` へ落とす。
- if cond / for cond / switch tagは `simple_statement_expr` がinternal treeから直接取り出す。
- `simple_statement_expr` は `SimpleExpression` ならそのexpressionを返し、assignment/send/incdec/labeled/bad-labelならGo parserと同じerror messageを出して `BadExpr` を返す。
- switch outputの分岐を `type_guard: Option` 経由からnested exhaustive matchへ変えた。type-switch guardの場合とplain statementの場合で別々にASTを組み立てるため、「plainであるはず」の値を再decodeしない。
- `make_expr` と `stmt_found_name` は使用箇所がなくなったため削除した。

## 設計のtrade-off

error用の `BadExpr` 範囲を作るには、internal `SimpleStatement` の `Pos` / `End` が必要だった。`SimpleAssignment` はnonempty `ExprList1` からfirst/lastを取れるが、`SimpleIncDec` のendはGo AST側と同じく `tok_pos + 2` を自分で計算する。send/labeled/bad-labelもAST position rulesを一部写す形になった。

これはtype systemの不足というよりboundary設計の摩擦である。Go parserのdiagnosticがstatement全体のrangeを必要とする以上、internal treeにも位置計算が要る。一方で同じ規則を `ast` 側と `parser` 側へ分散させるとdriftしやすい。今後の候補としては、parse時にtree nodeへsource spanを保持するか、position計算をshared helperとして寄せるかがある。今回はbehaviorを変えないことを優先し、小さな duplicationを受け入れた。

switch側では最初 `type_guard` を `Option TypeSwitchGuard` へ一度絞り、plain側で残りをdecodeする形をやめた。nested matchにするとtype-switch/plain/no guardをそのままexhaustiveに処理でき、impossible caseを表現する必要がない。これはsum typeのexhaustivenessがうまく効いた場所だった。

## `.gomi` とgenerated artifactの観測

signatureが変わったexact private claimは `parse_classic_for_tail` の1件だけだった。`SimpleStatement` 自体は前回durable type claim済みで、今回追加したhelperに使われる型も新規public typeではなかったため、W0005の件数はさらに小さい。

`Option SimpleStatement` を保持するようになったため、generated `externs.go` にはそのinstantiation用のADT constructor registrationが増えた。一方、`type_guard` の一時 `Option TypeSwitchGuard` がなくなり、対応するregistrationは消えた。compiler-generated metadataは使用している型instantiationへ追従することがdiffから確認できた。手書きGoの追加はない。

generated `parser.go` は引き続き `//line` 位置ずれで大きなdiffになる。今回は削除も多く、generated diffは追加より削除が大きい。

## 観測したGom機能の充足・不足

- 充足: `SimpleStatement` からexpression抽出・error recovery・位置計算をすべてexhaustive matchで書けた。新しいsimple alternativeが増えた場合、guard extractionとboundary両方がcompile errorで更新を要求される。
- 充足: if/for/switchの3箇所で同じhelperを使えた。Go parserの `makeExpr` に相当する分岐を残しつつ、fake AST decodeだけを消せた。
- 充足: nested matchにより「type-switch guardでないplain guard」をわざわざ型へ分けずに処理できた。小規模なcontrol flowならsubset型を作らなくても読みやすい。
- 摩擦: `BadExpr` のrange計算のため、AST側の `Pos` / `End` 規則をparser-internal treeにも一部写す必要があった。特にincdecの `+2` はtoken幅に依存する知識で、typeだけではdriftを防げない。
- 摩擦: `Option` にmapのような合成helperが見当たらず、`simple_statement_opt_boundary` / `simple_statement_expr_opt` を手書きした。小さいが同形コードは増えやすい。stdlibに `Option.map` 相当があればboundary変換はより短く書けるはず。

## 検証

- 実装直後の `gom test parser` は既存267 runを維持した。
- incdec/send guard oracle追加後は 270 run / 0 failed / 1 skipped。
- repo root の `sh scripts/check-goparser.sh` では generated artifact再生成、`gom test ast scanner parser`、`go test ./...` まで通った。全体では 371 run / 0 failed / 1 skipped。

behavior/diagnosticを変える変更は入れていない。assignment、illegal label、incdec、sendをguard位置へ置いたinvalid recoveryがGo oracleと一致した。
