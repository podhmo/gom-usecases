# goparser import spec modernization メモ

2026-12-05。value spec tail modernizationに続き、import specのoptional nameとimport path recoveryをparser-internal treeへ分けた観測。今回はbehavior preservingな初期commitのあと、oracle追加で見つかった既存diagnostic gapを別commitで修正した。

## 先に洗った valid / invalid case

既存 valid oracleは次を覆っていた。

- plain import: `import "fmt"`
- named import: `import alias "fmt"`
- dot import: `import . "fmt"`
- grouped import
- import comment association

invalid側は未カバーだったため、まずmissing pathを2件追加した。

```go
package p
import
```

```go
package p
import alias
```

さらにnon-string literalを試した。

```go
package p
import 123
```

初期実装ではこのcaseでGo oracleとdiagnosticがずれた。

```text
got  ["2:8: missing import path"]
want ["2:8: import path must be a string"]
```

recovered AST自体はこの入力では一致していたが、error messageが違った。これは `STATUS.md` に残っていた non-string literal import path gapの再現である。

## やったこと

behavior/diagnosticを変えない最初のrefactorでは次を分けた。

- `ParsedImportName`
  - `ImportNameAbsent`
  - `ImportNameNamed ImportLocalName`
  - `ImportNameDot token.Pos`
- `ParsedImportPath`
  - `ImportPathString ImportStringPath`
  - `ImportPathMissing token.Pos`

これにより、optional import nameを `nil` identifierで表したり、missing pathをmutableな zero value (`end = pos`, `value = ""`)として組み立てたりする必要がなくなった。nil pointer、`token.NoPos`、empty stringは `import_name_boundary` / `import_path_boundary` / `ast.ImportSpec` boundaryでだけ作る。

その後のbehavior修正commitでは `ParsedImportPath` に `ImportPathNonString token.Pos` を足し、Go parserと同じ分岐にした。

- string literal: path/value/endを保持してconsume
- non-string literal: `import path must be a string` を出してconsume
- literal以外: `missing import path` を出し、`advance exprEnd` 相当で同期

non-string literalのerror修正はoracle-drivenで、refactor commitとは別commitにした。

## 設計のtrade-off

`ImportPathNonString` と `ImportPathMissing` はboundaryでは同じempty `BasicLit` へ落ちる。それでもalternativeを分けたのは、parseされたrecoverable shapeとdiagnostic causeが違うためである。現在はdiagnosticをparse中に出すのでboundaryはその区別を必要としないが、treeが「すでに潰れたoutput shape」ではなくparser domain stateを持つ方が、今後validationやerror生成を移すときに情報を失わない。

`ImportNameNamed` は `Ptr ast.Ident` ではなく `name_pos` / `name` のrecordにした。identはleafなのでAST形を使っても大きな問題ではないが、今回の対象はnil identifierをdomain stateに使わないことだったため、 construction自体もboundaryへ寄せた。

`parse_import_spec` 内のmutable refは消えた。元実装はearly returnの代わりに `mutable_end` / `mutable_path` を書き換えていたが、sum typeにするとvalid/missing/non-stringの各alternativeを値として返せる。ここはGomのvalue-orientedな書き方が明確に有利だった。

## `.gomi` とgenerated artifactの観測

新しいinternal typeは durable claimで隠した。

```gomi
//gom:private type ImportLocalName
//gom:private type ImportStringPath
//gom:private type ParsedImportName
//gom:private type ParsedImportPath
```

signatureが変わったexact private claimは `parse_import_name` の1件だけだった。`parse_import_path` / boundary helperは再生された `.gomi` でexact private claimとして追従した。`ImportPathNonString` constructor追加はdurable type claimではsignature driftにならず、追加のW0005は出なかった。type-levelな内部表現の拡張をdurable claimが安定して隠せている。

generated `parser.go` は `//line` 位置ずれで非常に大きなdiffになった。今回の `.gom` diffは100行未満だが、file前方にあるimport spec helperを変えたため、後続のほぼ全体のline mappingが動いた。正しさには影響しないが、front-of-fileにある便利helperを変えるとreview noiseが特に大きいことが分かった。

## 観測したGom機能の充足・不足

- 充足: optional nameを `Absent/Named/Dot` に閉じられた。nilをparser-internal stateとして使わず、boundaryの `ImportNameAbsent -> Go.nil ()` に限定できた。
- 充足: mutable refを使わず、valid/missing/non-string pathを値として返せた。Gomではcontrol flowごとの代入を避けてalternativeを返す方が自然だった。
- 充足: `token.Token.IsLiteral` はGo interop経由でそのまま呼べた。Go parserの条件分岐を写すのに追加shimは要らなかった。
- 充足: internal treeを先に引いたことで、non-string literalとmissing tokenのbehavior差を小さな別commitで修正できた。これはmodernizationがbehavior修正を後押しした例。
- 摩擦: boundaryでは同じ形へ潰れるinvalid alternativeを残すかどうかはtypeだけでは決められない。今回はdiagnostic causeを残す方針を取ったが、どこまでをparser domain stateとして保持するかは設計判断が必要だった。

## 検証

- behavior preserving refactor時点で `gom test parser` は既存273 runを維持した。
- missing path 2件とnon-string literal 1件を追加後は 276 run / 0 failed / 1 skipped。
- repo root の `sh scripts/check-goparser.sh` では generated artifact再生成、`gom test ast scanner parser`、`go test ./...` まで通った。全体では 377 run / 0 failed / 1 skipped。

最初のrefactor commitはbehavior/diagnosticを変えていない。non-string literal向けのdiagnostic/recovery修正だけを別commitに分け、Go oracleと一致することを確認した。
