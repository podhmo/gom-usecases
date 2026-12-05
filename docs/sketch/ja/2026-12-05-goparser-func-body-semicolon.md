# goparser: function body前のsemicolon/newline recovery

## 対象

Go parserはfunction declarationのbody有無を3分岐する。

- `{` ならbodyを読む
- `;` ならconsumeし、次が `{` なら `unexpected semicolon or newline before {` を出してbodyを読む
- それ以外はbodyなしdeclarationとしてsemiを読む

goparserはbodyがある場合だけ読み、最後に一律 `expect_semi` していた。改行後の `{` が
別declarationのように扱われ、diagnosticとrecovered ASTがずれていた。

## behavior fix

`parse_func_decl` をupstreamと同じ3分岐にした。これにより次はbodyなしdeclarationとしてvalidのまま、
改行後やexplicit semicolon後の `{` だけがinvalidになる。

```go
func f();
func f()
{ }        // unexpected semicolon or newline before {
func f() ; { } // 同じdiagnostic
```

oracleへ次を追加した。

```go
"package p\nfunc f()\n{ }\n"
"package p\nfunc f() int\n{ return 1 }\n"
"package p\nfunc f() ; { }\n"
```

結果は420 run / 0 failed / 1 skipped。これでSTATUSに残っていたless-common diagnostic gapは
一旦すべて解消した。完全なerror-path auditは引き続き未実施。

## 観測

body presence自体は `ParsedFuncDecl.body: Option` としてすでに分離されていた。不足していたのは
「semicolonをconsumeした後にbodyがある」というrecovery shapeだけだった。今回は大きなtree変更なしに、
upstreamのcontrol flowを素直に写す方が簡潔だった。`.gomi` のsignature変更もない。
