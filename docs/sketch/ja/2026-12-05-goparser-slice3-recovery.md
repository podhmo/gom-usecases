# goparser: 3-index sliceのmissing index recovery

## 対象

`a[1:2:]` と `a[1::3]` はGo parserがparse時にdiagnosticを出し、missing indexへ
`BadExpr` を入れる。goparserは `high` / `max` を `Option ast.Expr` として保持していたものの、
colon位置を残していなかったためdiagnosticもrecovery nodeもなかった。

## behavior fix

upstreamは次を出す。

```go
a[1:2:]  // final index required in 3-index slice
a[1::3]  // middle index required in 3-index slice
a[::]    // middle/final両方。ただし通常modeでは同じ行の2件目はsuppressされる
```

`parse_slice_tail`で2つのcolon位置を保持し、3-index sliceでmiddle/finalがない場合は
upstreamと同じ位置にerrorを出す。recovered ASTにも同じrangeの `ast.BadExpr` を入れる。

oracleへ次を追加した。

```go
"package p\nvar _ = a[1:2:]\n"
"package p\nvar _ = a[1::3]\n"
"package p\nvar _ = a[::]\n"
```

結果は411 run / 0 failed / 1 skipped。`missing middle/final indices in 3-index slices`
のknown diagnostic gapは解消した。

## 観測

ここでは内部domain stateとしての `Option` 化はすでにできていた。不足していたのは
「失われたtoken position」だけで、大きなtree rewriteは不要だった。parser-internal modernizationと
diagnostic parityは別々に進められるが、positionをdropしないことが後者の前提になる。

`.gomi`のsignatureは変わらず、exact private claimの更新は不要だった。
