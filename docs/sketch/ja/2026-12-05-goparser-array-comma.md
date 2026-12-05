# goparser: array lengthのcomma recovery

## 対象

array type declarationでlengthの後にcommaがある場合、Go parserはerror recoveryのため
commaを1つconsumeし、`unexpected comma; expecting ]` を出す。goparserは `finish_array_type` が
すぐ `]` をexpectしていたため、diagnostic position/messageがずれていた。

## behavior fix

`finish_array_type` で `]` の前にcommaを見た場合、comma位置に
`unexpected comma; expecting ]` を出してconsumeする。その後は従来どおり `]` と要素型を読む。
`[1,2]` のようにcomma後にさらにtokenがある場合は2件目以降が通常modeのsame-line suppressionに
従って隠れる。

oracleへ次を追加した。

```go
"package p\ntype T [1,]int\n"
"package p\ntype T [1,2]int\n"
"package p\ntype T [1,2,]int\n"
```

結果は417 run / 0 failed / 1 skipped。`array-length trailing commas` のknown diagnostic gapは解消した。

## 観測

この修正はtree rewriteではなく、upstreamが「invalidでも進む」ために用意しているtoken-level recoveryを
そのまま再現するものだった。comma位置は失われていなかったため、内部型の変更や `.gomi` 更新は不要だった。
