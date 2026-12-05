# goparser: function typeのtype parametersとempty list recovery

## 対象

Go parserはfunction typeでもtype parameter listをerror recoveryのために一度読むが、
non-emptyなら `function type must have no type parameters` を出し、emptyなら
`empty type parameter list` だけを出す。goparserはfunction type側で `[` を読まず、
function declaration側でもempty listをempty `FieldList` として残していた。

## behavior fixと内部表現

`parse_type_parameters` の返り値を `Option (Ptr ast.FieldList)` にした。

- empty list: closing bracket位置に `empty type parameter list` を出し、`None` を返す
- non-empty list: `Some field_list` を返す
- function type: `Some` の場合だけopening bracket位置に `function type must have no type parameters` を出す
- function declaration: `ParsedFuncDecl.type_params` へ直接 `Option` を渡す

これでempty listを空sliceの `FieldList` と区別する必要がなくなり、absenceがparser-internalな
`Option` として表される。boundaryでnil `FieldList` へ落とすのは既存どおり。

oracleへ次を追加した。

```go
"package p\nfunc f[]() {}\n"
"package p\ntype F func[P any]()\n"
"package p\nvar f = func[P any]() {}\n"
```

結果は414 run / 0 failed / 1 skipped。`empty type-parameter lists` と
`type parameters on function types` のknown diagnostic gapは解消した。

## 観測

empty listを「0件のlist」ではなくabsenceとして返すと、function typeではnon-emptyだけを
追加diagnosticの対象にできる。ここでもGo ASTのnilable fieldを内部stateに使わない方針が
そのままdiagnostic分岐に効いた。

`.gomi`では `parse_type_parameters` のexact private claimだけがsignature変更対象だった。
先に新しいsignatureへ手動更新してから `gom info parser` を実行するとwarningなく生成できた。
