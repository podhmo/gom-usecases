# goparser: channel type reassociation witness

## 対象

unary `<-` の後ろにchannel typeが来たとき、Go parserはそれをreceive expressionではなく
channel typeへre-associateする。従来のgom portも最終的な形は同じだったが、判定材料は
Go-shaped `ast.ExprChanType` であり、nested channelを辿る `reassoc_chan_node` は
`ast.ChanType.dir` の整数値 1/2/3 を直接読んでいた。

```gom
// beforeの分類値
// 1: send-only (chan<- T)
// 2: receive-only (<-chan T)
// 3: bidirectional (chan T)
```

parser内部で整数encodingを使い、AST boundaryの `ast.ChanDir` を再decodeするのは
modernization対象として残っていた。

## behavior preserving refactor

`ParsedExpr` にroot-onlyのchannel witnessを追加した。parentheses、unary、binary、
selector、callなどでrootが変わった式ではwitnessを持たない。特にparenthesisでは
`chan_type = None` にする。これはGo parserが `<-(chan int)` のような形をchannel typeへ
re-associateせずunary receiveとして扱う構造に対応する。

```gom
type DirectedChanTypeData = {
  begin: token.Pos,
  arrow: token.Pos,
  value: ast.Expr,
  value_chan: Option (Ptr ParsedChanType),
}

type BothChanTypeData = {
  begin: token.Pos,
  value: ast.Expr,
  value_chan: Option (Ptr ParsedChanType),
}

type ParsedChanType =
  | ParsedChanSend DirectedChanTypeData
  | ParsedChanRecv DirectedChanTypeData
  | ParsedChanBoth BothChanTypeData
```

nested channelはASTではなく `value_chan` witnessで辿る。再帰treeは `Option (Ptr ParsedChanType)`
で明示的にindirectionを入れている。`ParsedChanBoth` には `arrow` fieldがないので、
bidirectional channelの `token.NoPos` はGo-shaped `ast.ChanType` boundaryでだけ作られる。

reassociationの終端状態も整数ではなくclosed alternativeにした。

```gom
type ChanReassocEnd =
  | ChanReassocEndSend token.Pos
  | ChanReassocEndOther
```

`reassoc_chan_tree` はsend-only chainだけをrecursiveに辿り、rootとnested nodeを
receive-only shapeへ組み替える。diagnosticはparse中に出す点は従来どおりで、tree構築は
完全にはpureではない。

## oracle coverage

valid caseとしてnested channelを5件追加した。

```go
"package p\ntype C0 <-chan chan int\n"
"package p\ntype C1 <-chan<-chan int\n"
"package p\ntype C2 <-chan<-chan<-chan int\n"
"package p\ntype C3 chan<-chan int\n"
"package p\ntype C4 chan<-chan<-chan int\n"
```

ただしtype declarationの `type C <-chan ...` はtype parserが先頭ARROWを直接
`parse_chan_type_annotated` へ入れるため、unary `<-` からのre-association経路をあまり
直接検証しない。そこでexpression contextのconversionも追加した。

```go
"package p\nfunc f(ch chan int) {\n\t_ = (<-chan<-chan int)(ch)\n}\n"
"package p\nfunc f(ch chan int) {\n\t_ = (<-(chan int))(ch)\n}\n"
```

1件目はnested channel witnessのrebuildを通り、2件目はparenthesized channel typeを
re-associateせずwitnessを消す経路を通る。

invalid recovery caseとして次を追加し、ASTとdiagnostic position/messageをGo oracleと
比較した。

```go
"package p\ntype C5 <-<-chan int\n"
"package p\ntype C6 <-chan<- int\n"
"package p\ntype C7 <-chan<-chan<- int\n"
"package p\nfunc f(ch chan int) { _ = (<-chan<- int)(ch) }\n"
"package p\nfunc f(ch chan int) { _ = (<-<-chan int)(ch) }\n"
```

expression contextの2件は、それぞれsend-only chainで終わったときの
`expected channel type` と、nested receive-only channelへ入ったときの `expected 'chan'` を
通る。結果は393 run / 0 failed / 1 skipped。behavior preserving commitでfailureは変わらず、
coverage追加commitでrun数だけ増えた。

## うまくいったこと

recursive sum typeはそのままcompileできた。nested channel rootを `Ptr` 経由でwitnessへ入れ、
`match` でsend/recv/bothをexhaustiveに扱う形は、この種の構文的re-associationに向いている。
従来のtuple `(ast.ChanType, Int, token.Pos)` で返していたfinal direction/positionも、
`ChanReassocEndSend token.Pos` にすると「send-onlyで終わった場合だけpositionがある」ことが
typeから読める。

## 残る制限・違和感

`ast.ChanDir` boundaryではまだ整数bit値へ変換している。

```gom
fn chan_dir (value: Int) -> ast.ChanDir = Go.conv value : ast.ChanDir
```

これは `ast` 側にも既存メモがある制限で、Goのexported constants `SEND` / `RECV` と同じ名前を
Gomのtop-level letとして宣言できないためである。大文字始まりはconstructor syntaxとして扱われる。
したがってparser内部ではsum type化できても、Go互換ASTへ落とす最後の場所ではmagic int相当の
bit値が残る。interop向けにnamed constantを受け渡す仕組みか、boundary shim側でexported constantを
直接参照する形があるとよい。

また、witnessはASTとは別にsyntax shapeを保持するため、構築時に `value.expr` と
`value.chan_type` の両方を更新する必要がある。今回はroot-onlyかつ対象がchannel typeに限られる
ので小さいが、同じ方式を全expressionに広げると「ASTをeagerに作る」と「internal treeを作る」の
二重構築が増える。最終的にはAST loweringをboundaryへ寄せ、内部treeだけをparserが持つ方が
自然に見える。

generated `externs.go` には `Option (Ptr ParsedChanType)` のinstantiationに対応する
`rt.RegisterADTConstructors` blockが追加された。これはgenerated artifactとしては正しいが、
parser-internal typeを増やすたびにruntime metadata差分が出る点は、差分reviewではnoiseになる。

## `.gomi`

`DirectedChanTypeData`、`BothChanTypeData`、`ParsedChanType`、`ChanReassocEnd`、
`ChanReassocResult` はdurable `//gom:private type T` claimで隠せた。先にclaimを入れてから
`gom info parser` を実行したので、前回struct fieldで再現したaccidental public declaration問題は
出なかった。exact claimでは `reassoc_chan_node` が消え、`reassoc_chan_tree` /
`reassoc_recv_result` / `chan_parsed_expr` / `parse_chan_type_annotated` が追加された。

## 検証

repo rootで `sh scripts/check-goparser.sh` を実行し、latest `podhmo/gom` mainとの同期、
`gom fmt`、generated Go再生成、`gom test ast scanner parser`、`go test ./...` まで通った。
最終結果は393 run / 0 failed / 1 skipped。
