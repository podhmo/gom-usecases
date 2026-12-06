# goparser: Gom language/compiler/stdlib/Go interop gap inventory

2026-12-06

## 目的と読み方

`goparser/` の scanner / AST / parser 移植記録を横断し、Gom 言語、compiler/toolchain、stdlib、Go interop のどこが十分で、どこに摩擦・不足・bug候補が残るかを集計する。これは移植完了報告ではない。次に `podhmo/gom` 側へissue化・設計化・計測化すべき候補の inventory である。

分類は次の意味で使う。

- **issue候補**: 再現またはprofileがあり、upstreamへ持ち込む価値が高い
- **設計候補**: 単純なbugではなく、言語/境界設計の判断が必要
- **運用摩擦**: repo側toolingで軽減済みでも、upstream toolingへ移せる余地がある
- **受容済み境界**: 不足ではあるが、現行方針ではcoreへ入れない、またはadapterで扱うと決まっている
- **解消済み**: 過去memoではgapだったが、latest mainでは解消または公式方針が確定している

個別の移植判断の履歴は繰り返さず、証拠memoと最小再現へのリンクを付ける。リンク先のmemoは観測時点の記録なので、現行状態の判断はこのinventoryの分類を優先する。

## 総括

scanner / AST / parser の核心は `.gom` で書けた。特に closed sum type、exhaustive `match`、record、`Option`、scoped `Ref`、Go `token` interop、Go oracle adapter は移植の主軸として十分だった。upstream `go/parser` の valid/invalid corpus、`.go2`、`.src`、parse-depth matrix、regression input tables、real Go corpusまで complete `go/ast` と exact error列で比較できる状態になっている。

一方で、実用上の大きなgapは correctness より performance と tooling に残っている。

1. **Go named primitive typeの比較が `rt.Equal` / `reflect.DeepEqual` へ落ちる**。parser hot pathでは `token.Token` / `token.Pos` 比較が多く、profile上も大きい。
2. **Go AST boundaryのreflection adapterが高い**。coreだけでなく `adapter.ToGoNode` まで含めると、実行時間・allocationが大きく増える。
3. **compiler/toolingの navigation はdefinition jumpまで強いが、occurrence発見・references・batch inspectが弱い**。gom-usecases側wrapperで補ったが、upstream側の未決事項である。
4. **`.gomi` interface管理は大きく改善したが、内部実装を頻繁に変える大規模コードではまだ運用負荷がある**。特にfn/letのexact private claim、public/private noise、後からprivate化したtypeを参照するpublic APIの扱いが残る。
5. **Go exact compatibilityの不足は多いが、その多くはbugではなく受容済みboundaryである**。Go interface declaration、unexported marker method、uppercase exported API、exact 1-field struct、mutable `scanner.Scanner` / `scanner.ErrorList`、FileSet internals、object resolutionはidiomatic coreへ戻さない。

## うまくいったこと

| 領域 | 観測 | 証拠 |
| --- | --- | --- |
| closed sum type / exhaustive `match` | AST、parser-internal tree、witness、bailout、sync state、error recovery形状を閉じたalternativeで書けた。alternative追加時にboundary更新漏れがcompile errorになる | [type-switch](2026-12-05-goast-type-switch-modernization.md), [simple statement](2026-12-05-goparser-simple-statement-modernization.md), [sync state](2026-12-05-goparser-sync-state-sum.md) |
| `Option` + 小さいrecord | `token.NoPos`、nil identifier、empty slice、bool/positionのsentinelをparser内部から外せた。correlated optional stateはsum constructorへ寄せられた | [composite pos](2026-12-05-goparser-composite-pos-option.md), [sync pos](2026-12-05-goparser-sync-pos-option.md), [import spec](2026-12-05-goparser-import-spec-modernization.md) |
| scoped `Ref` mutation | scanner/parser state machineをGoのmutable実装へ近い形で写せた。mutationはscanner lifetimeやparser stateへ閉じ込められた | [2026-12-01 fit memo](2026-12-01-goast-port-gom-fit.md#追記-scanner-core-移植で見えたこと-2026-12-02) |
| self-tail recursion / loop lowering | scanning loop、suffix loop、statement listを再帰で書いてもgenerated Goではloop相当になり、real corpusで動いた | [2026-12-01 fit memo](2026-12-01-goast-port-gom-fit.md#追記-primary-expression-suffix-移植で見えたこと-2026-12-02) |
| `import go` / named Go type | `go/token` の `Token` / `Pos` / precedence / keyword lookup / `token.File` line tableを直接使えた。FileSet全体を移植せずに正確なposition semanticsを保てた | [2026-12-01 fit memo](2026-12-01-goast-port-gom-fit.md#追記-parserscanner-移植に必要な依存と機能境界-2026-12-02) |
| Go interop surface拡張 | `Go.Slice.append`、`Go.Map.entries`、宣言要素を含む `List` ↔ `Go.Slice` conversionにより、初期のhandwritten generic shimを減らせた | [2026-12-03 main update](2026-12-03-goast-main-update-fit.md) |
| 1-field function record / ADT metadata | cyclic visitor typeはtyped recordで書け、reverse adapterのADT variant tableはcompiler-generated metadataへ置き換えられた | [2026-12-03 main update](2026-12-03-goast-main-update-fit.md) |
| parser-internal tree / witness | Go parserのin-place rewriteやsentinel decodeを、full internal ASTへ進めずとも局所的なtree/witnessで置き換えられた。type assertion、channel type、type parameter、struct/interface field、comm clause、case clauseなどで有効だった | [type assertion](2026-12-05-goparser-type-assertion-modernization.md), [type instance](2026-12-05-goparser-type-instance-tree.md), [comm clause](2026-12-05-goparser-comm-clause-modernization.md) |
| oracle/process tooling | structural diff、deep-input safe equality、depth mismatch fallback、coverage auditor、sync checker、inspect wrapperが揃い、巨大corpusを恒久testへ乗せられた | [process improvements](2026-12-06-goparser-process-improvements.md), [deep mismatch](2026-12-06-goparser-oracle-diff-deep-mismatch.md), [coverage auditor](2026-12-06-goparser-upstream-coverage-auditor.md) |

## issue候補 / 設計候補

### 1. Go named primitive typeのequality fallback — **issue候補（高）**

現状、`token.Token` や `token.Pos` のようなGo named primitive typeの比較は直接のGo `==` ではなく `rt.Equal` へ落ち、その先で `reflect.DeepEqual` を呼ぶ。parserはtoken比較を至る所で行うため、小さいreflection costがhot pathへ乗る。

再現とprofileは [performance/resource audit](2026-12-06-goparser-performance-resource-audit.md) にある。benchmark harnessは [`goparser/parser/bench_test.go`](../../../goparser/parser/bench_test.go)。`real-go-parser` では `rt.Equal` cumulative 14.46%、その下の `reflect.DeepEqual` は12.05%だった。generated `parser.go` には `rt.Equal` が338箇所あり、例は `rt.Equal(t_.Tok, token.COMMENT)` である。

upstreamの [generated equality comparators decision](https://github.com/podhmo/gom/blob/main/docs/decisions/2026-11-05-generated-equality-comparators.md) では、named Go typeはGomがrepresentationを所有しないため `EqRuntime` fallbackと明示されている。したがってこれはsemantic bugではなく、**opaque layoutでもunderlying scalarが分かるnamed primitiveへ限り、native comparisonまたはper-type comparatorを生成できるか**という最適化/design issueである。

次のupstream issue/design候補:

- imported named scalar typeのunderlying kindをboundary oracleから保持し、immutable scalarなら `==` へlowerする
- `token.Token` / `token.Pos` のようなhot typeだけでよいので、correctnessとsemantic差（nil、pointer、NaN、dynamic type）を限定したperf investigationを作る
- equalityだけでなく、`token.Pos` 比較や算術に `Go.conv` が必要な点も同じ調査対象にする。ただしarithmetic widening/narrowingはequalityより意味設計が大きい

### 2. reflection-based Go AST adapterのcost — **設計候補（高）**

`adapter.ToGoNode` はintentionalなreflection boundaryだが、実利用costが大きい。`real-go-parser` ではcore単独13.5msに対しadapter込み19.9msで、差分約6.4msが全体時間の約32%だった。allocationでもcore 2.0MiB/op・45k allocs/opからadapter込み2.9MiB/op・89k allocs/opへ増えた。詳細は [performance/resource audit](2026-12-06-goparser-performance-resource-audit.md)。

これはGom compiler bugではない。idiomatic coreへGo形状を入れない代償として、boundaryでreflection conversionを使っているためである。ただし実用上の `go/ast` 互換surfaceでは無視できない。

次の設計候補:

- compiler-generated ADT metadataを使ったtype-specific converter生成
- hot node shapeだけの手書きfast path
- adapter APIを木全体のround-tripではなくstreaming/visitor境界へ分ける
- so-called Go-facing compatibilityをどこまで要求するかのproduct判断

まずはupstream issueというより、goparser側でconverter生成prototypeを計測するのがよい。compiler issue化するなら、ADT metadataから変換コードを生成する一般的な要否として分けるべきである。

### 3. scanner/parser coreのconstant factor — **計測候補（高）**

equality fallbackを除いても、core自体はreal corpusでstdlibの約7-9倍、allocation volumeで約2.2-3.2倍だった。`scanner.Scan`、`scanner.next`、`parser.next0`、comment処理、AST node allocationがprofile上位にある。`deep-paren-2048` ではallocation量がstdlibとほぼ同じでも時間は10.8倍で、allocationだけが原因ではない。

再現は同じく [performance/resource audit](2026-12-06-goparser-performance-resource-audit.md) と `parser/bench_test.go`。ここは1つの機能不足ではなく、次の分離計測が必要である。

- equality修正後に残るcostを再計測する
- `Ref` state更新、immutable value構築、curried/partial application、ADT payload extractionのどれが支配的かをgenerated code単位で見る
- `List` / `Go.Slice` boundary copyとscanner token列のallocationを分ける
- retained heapの測定方法を作る。現行harnessはallocation volume/allocation回数の代理指標しか持たず、live heap比較は不安定だった

### 4. `gom inspect` のoccurrence discovery / references — **issue候補（中、既にupstream未決）**

definition jump自体は強い。type occurrence、constructor expression/pattern、cross-package constructor/type、field owner jumpは実用になった。不足しているのはjump精度ではなく、exact `FILE:LINE:COL`をagentが作る入口である。

再現とprototypeは [inspect wrapper memo](2026-12-06-goparser-inspect-wrapper.md)。確認済みの点:

- declaration名そのものの位置は現行 `found:false`
- whitespaceや列ずれでhitが変わる
- workspace symbol search / references / renameは対象外
- `ParserState` は `parser.gom` だけで174 lexical occurrenceあり、手作業では実用的でない
- wrapperは `gom inspect` をoccurrenceごとに起動するため、全件探索はcompiler起動costを払う

upstream `open-questions` には既に「大きなfileでのsymbol definition/reference navigation改善」があり、wave98 lane D採択と書かれている。新規issueではなく、その設計へ次の実証を入力するのがよい。

- declaration名位置でもdefinition自身を返すか
- 複数位置を1 processで検査するbatch mode
- workspace symbol search / references
- lexical wrapperをどこまで正式運用にするか

### 5. `.gomi` interface lifecycle — **運用摩擦（中、一部既にupstream未決）**

大きく改善した。durable `//gom:private type T`、W0005、`gom info --repair-private`、W0007 suppressionで、parser-internal modernizationの主な事故は減った。現行状態は [main1589 recheck](2026-12-06-goparser-main1589-recheck.md) が新しい。

残る摩擦:

- internal type追加時にdurable type claimを忘れると、一度public draftへ出る。W0007でinvalid artifactは抑止されるが、「internal typeを足したらprivateにしたい」意図を先に宣言する運用は残る
- `fn` / `let` のexact private claimはsignature変更でdriftする。`--repair-private` はあるが、name-only durable claimはない
- `.gomi` diffにはpublic API変更とprivate claim noiseが混ざり、review時に分けて読む必要がある
- typeを後からprivate化したとき、既存public fn/type aliasがhidden typeを参照するrepair境界はupstreamのlive itemである

再現は [stage3 repro](2026-12-05-goast-parser-stage3-repros.md#1-gomi-private-claim-は-exact-representation-でstale-になると-internal-type-が-draft-public-surface-へ出る)、[type instance memo](2026-12-05-goparser-type-instance-tree.md#gomi-の-bootstrapping)、[rhs context memo](2026-12-06-goparser-rhs-context.md#かつての-gomi-不整合は一部だけ解消)。現行改善と残件は [main1589 recheck](2026-12-06-goparser-main1589-recheck.md)。

これは単一bugではない。upstream側には既に「既存public fn/let/type aliasがprivate化されたtypeを参照する場合のrepair境界」がlive itemとしてある。goparserからは、public/private noise分離と忘れ防止warningの実例を追加入力するとよい。

### 6. generated Go name collisionの命名制御 — **運用摩擦（低〜中）**

`TypeParamCallArg` recordと `type_param_call_arg` helperが同じgenerated Go identifierへ行き、W0602でsuffix付き回避になった。compileは通るが、generated Go名がsource spellingからずれる。goparserではhelperを `make_type_param_call_arg` へrenameして回避した。再現は [expr root witness memo](2026-12-05-goparser-expr-root-witness.md#generated-go-name-collision)、現状確認は [main1589 recheck](2026-12-06-goparser-main1589-recheck.md#generated-go-name-collision-w0602)。

spec上、非公開宣言のsuffix dedup自体は意図された挙動である。ただし大きな生成物では「どちらが押し出されたか」「sourceでどうrenameすれば安定するか」を読み解くcostがある。優先度は低いが、diagnosticにrename候補や両方のsource位置を十分出すか、generated name stabilityの運用guideを強化する余地はある。

### 7. Go named scalar conversion / arithmetic ergonomics — **設計候補（中）**

`token.Pos` はGo named intだが、Gom側ではopaqueなinterop typeとして扱われるため、大小比較や算術には `Go.conv` が必要だった。`Char` とGo `rune` (`Int32`) の対応も明示変換が必要である。scannerでは `Int32` に寄せることで回避できたが、position-heavyなparserではconversion noiseが残る。

証拠は [2026-12-01 fit memo](2026-12-01-goast-port-gom-fit.md#追記-error-recovery-移植で見えたこと-2026-12-02) と [scanner section](2026-12-01-goast-port-gom-fit.md#追記-scanner-core-移植で見えたこと-2026-12-02)。`Char` ↔ `Int32` はupstreamでv1明示変換のままという方針だが、imported named scalar全般のequality/operator loweringとは別論点ではない。equality最適化issueへperformance evidenceと一緒に入力し、 arithmeticまで同じissueで解くかは分けて判断すべきである。

### 8. stdlib string/unicode/strconv surface — **受容済み境界だが需要観測あり**

現在もproject-local externとして残っているもの:

- [`ast/externs.gom`](../../../goparser/ast/externs.gom): Unicode whitespace、`strconv.QuotedPrefix` / `Unquote`
- [`scanner/externs.gom`](../../../goparser/scanner/externs.gom): CR stripping、byte search、decimal parse、panic helper
- [`parser/externs.gom`](../../../goparser/parser/externs.gom): `go/build/constraint` delegate

これらはupstream decisionどおり、包括的な `unicode` / `strconv` stdlibを作る根拠にはしない。`strip_cr`、`go_build_version`、`scanner_panic_size` は領域固有adapterと明示されている。背景は [2026-12-03 main update](2026-12-03-goast-main-update-fit.md#残った不足摩擦) と現行externファイル。

ただしgoparserは「文字列scanner/parserをGomで書く」需要そのものなので、今後同種需要が増えた場合の再評価材料になる。特に中間`List Char`を作らないrune/byte走査、不正UTF-8、error付きquote/unquote、byte offset付き文字列操作である。現時点では新規issueではなく、受容済み境界として件数を数えるに留める。

### 9. nil slice / empty slice exactness — **受容済み境界**

`Go.conv xs : Go.Slice a` はempty inputをGo ASTが必要とするnil sliceへ自動正規化しない。go/astはnil sliceとempty sliceをdeep equalityで区別するため、`slice_of_list` には `List.is_empty` guardが残る。現行コードは [`ast/externs.gom`](../../../goparser/ast/externs.gom) と [`parser/externs.gom`](../../../goparser/parser/externs.gom)。

これはconversion soundnessではなくGo API exactnessの境界調整であり、upstreamでも一般機能化しない判断が記録されている。再観測は [2026-12-03 main update](2026-12-03-goast-main-update-fit.md#残った不足摩擦)。issue候補にはしない。

### 10. panic/recover/deferがないことによるparser制御-flow差 — **受容済み設計差**

Go parserのbailoutはpanic/recoverによるnon-local exitで、nest depthやerror capで使われる。Gomではexplicit stateへ写す必要があった。これは実装できたが、各反復構造がbailoutを停止条件として扱う必要がある。deep switch入力では停止漏れが実際にbugとして出た。再現は [parse depth oracle completion](2026-12-06-goparser-depth-oracle-completion.md#1-nesting-bailout後のstatement列が停止しない)。

同様に `defer decNestLev(incNestLev(p))` のようなscoped cleanupは手動対であり、compilerが対の漏れを検査しない。ただし現状はexplicit stateでoracle一致まで行けている。すぐに言語機能要求へするのではなく、「panicを使わないport方針のinvariant」として扱う。scoped cleanup拡張はupstream側で既に現状維持のdecisionがあるため、再検討にはparser固有の強い実例が必要である。

### 11. immutable core vs Go mutation-heavy API — **受容済み設計差**

Go parser/astはin-place mutation、interface type、nullable field、object identityを多用する。Gom側はimmutable値とclosed sumへ寄せることで多くの部分を書き直せたが、次のcostは残る。

- Goの「objectを作って後でfieldを埋める」構築はrecord updateまたは再構築になる
- `<-chan` reassociationやtype parameter extractionのようなin-place rewriteは、value-orientedな再帰/witnessへデータフローを書き直す必要がある
- full expression/type internal treeへ進めない限り、eager `ast.Expr` とinternal witnessの2層表現が残る
- Go-shaped AST boundaryでは `nil` / `token.NoPos` / empty sliceが必要で、変換点は残る

これは言語不足というより実験が意図的に選んだtrade-offである。多くのmodernization memoでは、むしろclosed tree化によってupstream behavior gapが見つかった。代表例は [type assertion modernization](2026-12-05-goparser-type-assertion-modernization.md#設計の-trade-off)、[eager expr boundary](2026-12-05-goparser-eager-expr-boundary.md)、[control-flow guard modernization](2026-12-05-goparser-control-flow-guard-modernization.md)。

## 受容済みのGo exact compatibility境界

これらは不足ではあるが、現行実験ではcoreへ戻さない。Gom本体のissue候補として数える前に、そもそもexact Go compatibilityをどこまで要求するかのproduct判断が必要である。

| 境界 | 現状 | 証拠 |
| --- | --- | --- |
| Go interface declaration / unexported marker method | `.gom`から exact `go/ast` interfaceを宣言できない。adapter/shim責務 | [2026-12-01 fit memo](2026-12-01-goast-port-gom-fit.md#不足詰まったこと) |
| uppercase exported function/constant/type API | Go-facing exact APIはadapter側へ置く。`.gom`のtop-level命名規則とは意図的に違う | 同上 |
| exact 1-field struct representation | 1-field recordはGo defined typeへemitされる。node identityが必要なASTではmarker fieldやadapterで扱った | [2026-12-01 fit memo](2026-12-01-goast-port-gom-fit.md#追記-scopehelper-移植中の観測) |
| mutable `scanner.Scanner` / `scanner.ErrorList` | value-oriented scanner coreはあるが、exact mutable APIはadapter scope | [2026-12-01 fit memo](2026-12-01-goast-port-gom-fit.md#追記-scanner-core-移植で見えたこと-2026-12-02) |
| `token.FileSet` internals / serialization / red-black tree | scope外。`token.File` line tableだけnarrow dependencyとして使う | [completeness audit](2026-12-06-goparser-completeness-audit.md#milestone-5-inventory) |
| object resolution `Obj` / `Scope` / `Unresolved` / resolver / ParseDir / Trace | experiment scope外。oracleでも除外またはnormalizeする | 同上 |
| `Print` / `Fprint` / `CommentMap` / `SortImports` exact in-place semantics | conversion-oriented adapterへ置く。`SortImports` はinterior node identityを保存しない | [2026-12-01 fit memo](2026-12-01-goast-port-gom-fit.md#追記-conversion-adapter-api-から見えた機能境界) |

## 解消済みまたは公式方針が確定したもの

過去memoでgapだったが、inventory時点では新規issueへ数えないもの。

| 項目 | 現在の判断 | 証拠 |
| --- | --- | --- |
| ADT variant metadataのruntime discovery | compiler-generated metadataでmanual tableを削除できた。重複emit/readabilityもunit集約と複数行formatで解消 | [2026-12-03](2026-12-03-goast-main-update-fit.md), [2026-12-04](2026-12-04-goast-main-update-recheck.md) |
| cyclic visitor type | 1-field function recordで typed visitorを書ける | [2026-12-03](2026-12-03-goast-main-update-fit.md) |
| `Go.Slice.append` / `Go.Map.entries` / declared-element conversion | compiler-owned surfaceへ入り、handwritten generic shimを削除 | 同上 |
| `.gomi` positional payload括弧 bug | 再発していない | 同上 |
| type expression / qualified record literal / constructor / field / builtin constructorへのinspect jump | goast規模では実用的。ambiguous fieldもowner-aware jumpで改善 | [2026-12-04](2026-12-04-goast-main-update-recheck.md), [2026-12-05 main91](2026-12-05-goast-main91-recheck.md) |
| durable private type claim / stale claim warning / repair assistant / invalid public draft suppression | `//gom:private type T`、W0005、`--repair-private`、W0007が入った | [main91](2026-12-05-goast-main91-recheck.md), [main1589](2026-12-06-goparser-main1589-recheck.md) |
| `type alias Mode` spelling carry | `.gomi`再生成で `Mode` が保たれる | [main91](2026-12-05-goast-main91-recheck.md) |
| `_test.gom` stale artifact | 現行 `gom test` が旧artifactを自動削除する | [main91](2026-12-05-goast-main91-recheck.md) |
| generated `//line` invocation path | module root基準へ安定した | 同上 |
| generated artifact byte reproducibility | `gomEq` / `gomShow` / temp名のfile tagがartifact-facing path由来になり、root/subdir invocationでbyte-identicalになった | upstream wave93 lane E。gom-usecases側の旧記録は [main91](2026-12-05-goast-main91-recheck.md#generated-artifact-reproducibilityの残り) |
| incremental cacheのline-layout freshness | line-layout fingerprintが入り、position-only editで再生成されるようになった | [main343144 recheck](2026-12-06-goparser-main343144-recheck.md) |
| nonempty list invariant | stdlibへは入れず、`ExprList1`のようなproject-local recordを使う公式方針。bugではない | [stage3 repro](2026-12-05-goast-parser-stage3-repros.md#2-list-は-nonempty-invariant-を表せずparser-では-local-record-へ迂回した), upstream decision |
| complex `match` scrutinee layout | formatterは変えず、`let`で名付けるstyle ruleが公式化された | [stage3 repro](2026-12-05-goast-parser-stage3-repros.md#3-長い関数適用を-direct-な-match-scrutinee-に置くと-formatter-output-が読みにくくlet-へ手動回避した) |
| compiler/runtime pseudo-version不整合 | repo scriptが `GOM_MODULE_REF` をpinする。module proxyの `@main` stalenessに依存しない | [expr root witness](2026-12-05-goparser-expr-root-witness.md#latest-runtime-resolution-の不整合), [sync checker](2026-12-06-goparser-upstream-sync-checker.md) |
| embedded guide drift手動copy | `scripts/check-goparser-sync.sh --update-guides` でlatest compiler embedded outputから同期できる | [guide update mode](2026-12-06-goparser-guide-update-mode.md) |
| oracle failureの `%#v` pointer dump | structural diffへ置き換え済み。120 lines / 8192 bytesにbounded | [process improvements](2026-12-06-goparser-process-improvements.md) |
| deep一致ASTの `reflect.DeepEqual` stack overflow | explicit-stack equality fast pathで回避 | [depth oracle completion](2026-12-06-goparser-depth-oracle-completion.md#4-深い一致astで-reflectdeepequal-がstack-overflowする) |
| deep不一致ASTの `cmp.Diff` stack overflow | depth 8192超ではbounded fallbackへ切り替え | [deep mismatch](2026-12-06-goparser-oracle-diff-deep-mismatch.md) |

## process / oracle toolingの残り限界

これらはGom言語そのものではないが、大規模検証を続けるうえでのtoolchain frictionである。

- deep mismatch fallbackはfirst mismatchだけでcomplete diffではない。wideだが浅い巨大構造では `cmp.Diff` が重くなる可能性が残る。[deep mismatch](2026-12-06-goparser-oracle-diff-deep-mismatch.md#残る制約)
- parserが返らないbugではstructural diffへ到達しない。timeout中の実行状況とimplementation読み合わせが必要だった。[switch depth oracle](2026-12-06-goparser-switch-depth-oracle.md#process改善の観測)
- generated `.go` は `.gom`前方の数行変更で `//line` がずれ、review diffが大きくなる。artifact freshness/reproducibilityとは別に、review toolingの問題として残る。upstream decisionでもcompiler出力は変えずreviewer toolingで扱う方針である。[typeparam list recovery](2026-12-06-goparser-typeparam-list-recovery.md#観測)
- coverage auditorのevidenceはsource内の構造的な目印を見るprototypeなので、rename/formatで保守的にexactが落ちる。coverage構造のauditであり、pass/fail確認の代替ではない。[coverage auditor](2026-12-06-goparser-upstream-coverage-auditor.md#観測)
- session analysis toolingはformatted detail textをparseするprototypeで、stable machine-readable export APIではない。[session analysis standard](2026-12-06-goparser-session-analysis-standard.md#なぜstandalone-api-clientにしないか)

## 次のaction候補の優先順

1. **Go named primitive equality optimization**: performance auditの数値を添えて `podhmo/gom` 側issue/designへ入れる。まずequalityに限定し、arithmeticは別scopeにする。
2. **adapter conversion prototype**: reflection adapterをそのまま最適化するのではなく、type-specific converter生成のprototypeでcore/adapterのcost差を測る。
3. **equality修正後のcore profile再計測**: scanner/parser coreのconstant factorを分解する。retained heap測定方法もここで作る。
4. **inspect navigationのupstream設計入力**: gom-usecases wrapperの174 occurrence / 6.3秒、declaration位置 `found:false`、batch inspect需要を既存live itemへ足す。
5. **`.gomi` repair境界のupstream設計入力**: private化後public APIがhidden typeを参照する例、exact fn/let claim driftの頻度、public/private noise分離の需要を整理する。
6. **stdlib string/unicode surfaceは今すぐissue化しない**: goparserの現行extern数と用途を記録し、今後別のGom製scanner/parserでも同じ shim が必要になった時点で再評価する。

## このinventoryに入れないもの

- object resolution depth limit、resolver、ParseDir、Trace、exact mutable `scanner.Scanner` / `scanner.ErrorList`、FileSet internals。従来どおりexperiment scope外
- Go exact compatibilityを無条件に全部実装する話。adapterで十分なものはGom本体の不足として数えない
- 個別parser behavior gapの一覧。upstream oracleで検出済みのものは修正済みか別behavior memoにあり、language-fit inventoryとは分ける

## 検証

このinventoryはdocs-onlyの追加である。最終検証としてrepo rootで `sh scripts/check-goparser.sh` を実行した。upstream compiler commitは `6b470f6c8c136a712b9c5a9aabe17ac85e2b3fb2`、runtime pseudo-versionは `v0.0.0-20261206064416-6b470f6c8c13` だった。結果は `gom test` 836 run / 0 failed / 1 skipped / warnings 0、`go test ./...` passed。scriptによる追加差分はなかった。
