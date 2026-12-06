# goast experiment status

## Stage 1: faithful port

The base layer contains a faithful first-pass port of the `go/ast` API surface.
Exact Go-facing interfaces and reflection/FileSet/mutation-heavy adapters live
in that layer's handwritten compatibility files.

## Stage 2: idiomatic core

The current layer prioritizes an idiomatic Gom core:

- expression, statement, spec, declaration, object-reference, and node alternatives are closed sum types
- nullable syntax positions use `Option` where the core representation can express them
- position dispatch and traversal are exhaustive matches over those sums
- filtering and package merging operate on typed alternatives rather than `Go.Any` type switches
- Go compatibility is separated into `goparser/adapter`; it converts syntax trees between the Gom core and `go/ast` with reflection at the boundary

The exact drop-in `go/ast` interface shims from stage 1 are intentionally not
part of this layer. They are recoverable from the base branch and will be
replaced by conversion-oriented adapters rather than in-place type erasure.

## Stage 3: tree-shaped modernization

Traversal is organized around `children_list` as the single direct-child tree
description. `children_list` is now a pure per-node constructor rather than a
mutation-driven reuse of traversal; `walk` consumes that tree generically, and
`preorder` is derived with pure recursion. This is the broad structural
refactor required before smaller modernizations. The `.gomi` surface has also
been narrowed so implementation helpers and test-only traversal helpers no
longer become exported Go API.

Currently verified:

- Gom smoke tests for comments, positions, traversal control flow, scope, unparen, and generated-file detection (13/13 passing, zero warnings)
- Go-oracle tests for expression positions, preorder traversal, and `Unparen`
- parser-backed oracle tests covering preorder child order across the broad fixture's interior node shapes, including adapter round-trip conversion
- real-Go-file corpus oracle tests using non-test files up to 100KiB from GOROOT's `go/ast`, `go/parser`, `go/scanner`, and `go/token` packages, comparing both preorder order and adapter round-trip conversion
- adapter-level `Fprint`, `NewCommentMap`, and duplicate-removing `SortImports` behavior against Go oracle results
- pure rebuild filtering for files and declarations against `FilterFile`/`FileExports` Go oracles, including input immutability
- deterministic `NodePackage` traversal in filename order
- package merging through typed `MergeOptions` against all eight Go `MergeMode` combinations
- final structural oracle audit comparing preorder order, `Pos`/`End`, and all exported syntax fields after adapter round-trip, excluding only the intentionally unsupported object-resolution fields

Known temporary regressions in this layer:

- `NewPackage` and exact drop-in interface adapters are intentionally rejected in this layer; `Print`/`Fprint`, `CommentMap`, and `SortImports` exist as conversion-oriented adapter APIs. Adapter `SortImports` copies the sorted syntax tree back into the input file and does not preserve interior node identity
- broad object `Data`/`Type` remain `Go.Any` because `go/ast` defines them as open-ended extension points

## Main Go-interop update

The layer has been updated against the current `origin/main` Go interop
surface. `Go.Slice.append`, `Go.Map.entries`, and declared-element
`List`/`Go.Slice` conversion removed three handwritten generic extern shims;
the remaining empty-list-to-nil-slice normalization is still explicit in the
`.gom` boundary helper. `walk` now uses the typed one-field function record
`type Visitor = { visit: Option Node -> Option Visitor }`, so visitor control
no longer passes through `Go.Any`. The reverse adapter derives Go struct to
Gom variant mappings and `Option` constructors from compiler-generated ADT
metadata rather than duplicating those shapes in handwritten tables. The
Go-domain mapping in `structTargets` remains handwritten because it is not ADT
shape information.

The 2026-12-04 main refresh additionally regenerates the experiment with the
wave80-83 toolchain. `basic_test.gom` now uses the native `_test.gom`
test-only file semantics; generated artifacts and interfaces were refreshed,
and the stale `basic_test_test.go` artifact was removed. Current `gom inspect`
can jump through the goast codebase from type expressions, qualified record
literals, constructors, unique record field names, and builtin `Option` /
`Result` constructors. ADT constructor metadata overlays are unit-aggregated
and multi-line formatted, so the earlier duplicate registration and huge-line
readability issues are no longer present. Detailed fit notes are in
`../docs/sketch/ja/2026-12-04-goast-main-update-recheck.md`.

The 2026-12-05 wave84-91 refresh regenerates artifacts with module-root-stable
`//line` paths and simplifies parser interface management with durable
`//gom:private type T` claims. `Mode` alias spelling now survives `gom info`
regeneration, and owner-aware field inspection reaches the correct implementation
declaration in the goast AST. Detailed fit notes are in
`../docs/sketch/ja/2026-12-05-goast-main91-recheck.md`.

The 2026-12-06 `1589eb7` refresh verifies the upstream `.gomi` private-claim
fixes. Public drafts that would reference private types are now omitted with
W0007 instead of producing an interface that fails E0201, and stale exact
private claims can be repaired explicitly with `gom info --repair-private`.
W0006 still reports contradictory private/public declarations. Detailed fit
notes are in `../docs/sketch/ja/2026-12-06-goparser-main1589-recheck.md`.
The later `15957dda` sync contains no compiler implementation change; it updates
the embedded interface-file guide and runtime pseudo-version. See
`../docs/sketch/ja/2026-12-06-goparser-main15957-sync.md`.

The type-switch guard modernization represents switch guards as a
parser-internal tree before lowering them to Go-shaped `SwitchStmt` /
`TypeSwitchStmt` boundaries. Bare and assigned type-switch guards no longer
need fake statement decoding in the switch control flow. Detailed fit notes are
in `../docs/sketch/ja/2026-12-05-goast-type-switch-modernization.md`.

The follow-up type assertion modernization carries a root type-assertion
witness through the expression parser. `x.(type)` is recognized through the
parser-internal `TypeAssertion` / `TypeAssertTypeKeyword` data rather than by
reading Go-shaped `TypeAssertExpr.type_ = None`; the `None` representation is
now produced only when lowering the guard to the Go AST boundary. Additional
oracle cases cover nested, parenthesized, initializer, and ordinary-expression
uses of `x.(type)`. Detailed fit notes are in
`../docs/sketch/ja/2026-12-05-goparser-type-assertion-modernization.md`.

The simple statement modernization keeps expression, assignment, send, inc-dec,
labeled, and invalid-label shapes as parser-internal `SimpleStatement`
alternatives until the enclosing statement kind is known. `RangeOrSimple` and
switch guards carry that tree while they may still become range clauses or
type-switch guards; conversion to Go-shaped `ast.Stmt` happens only at
`simple_statement_boundary` / switch boundaries. Additional oracle cases cover
non-identifier labels and labels in statement contexts that do not allow them.
Detailed fit notes are in
`../docs/sketch/ja/2026-12-05-goparser-simple-statement-modernization.md`.

The select communication-clause modernization keeps send, receive-assignment,
receive-expression, case, and default shapes as parser-internal alternatives.
Excess LHS arity remains in the internal tree for error recovery, while the
select boundary lowers the recovered one-expression/two-expression shapes to
Go-shaped `ast.CommClause`. Additional oracle coverage compares empty `case:`
recovery with Go. Detailed fit notes are in
`../docs/sketch/ja/2026-12-05-goparser-comm-clause-modernization.md`.

The control-flow guard modernization removes the remaining `make_expr` fake
AST decode for if conditions, for conditions, and switch tags. Headers keep
`SimpleStatement` values internally, extract valid guard expressions directly,
and lower only real init/post statements to Go-shaped AST boundaries. Switch
construction now uses nested exhaustive matches instead of re-decoding a
non-type-switch guard. Additional oracle coverage compares inc-dec, send, and
switch guard recovery with Go. Detailed fit notes are in
`../docs/sketch/ja/2026-12-05-goparser-control-flow-guard-modernization.md`.

The switch case-clause modernization distinguishes `case ExpressionList` from
`default` as parser-internal alternatives instead of using an empty expression
list as the internal default representation. Case expression lists keep the
nonempty `ExprList1` invariant, while the switch boundary alone lowers default
to the Go-shaped empty `ast.CaseClause.list`. Additional oracle coverage
compares empty switch `case:` recovery with Go. Detailed fit notes are in
`../docs/sketch/ja/2026-12-05-goparser-case-clause-modernization.md`.

The value-spec tail modernization distinguishes const/var initializer presence
as parser-internal alternatives rather than pairing an optional type with an
empty values list. Initializer expression lists keep the nonempty `ExprList1`
invariant; only the `ValueSpec` boundary lowers an absent initializer to the
Go-shaped empty values slice. Additional oracle coverage compares bare const
specs and missing-type var recovery with Go. Detailed fit notes are in
`../docs/sketch/ja/2026-12-05-goparser-value-spec-tail-modernization.md`.

The import-spec modernization keeps absent/named/dot import names and
string/non-string/missing import paths as parser-internal alternatives. Nil
identifiers, empty literal values, and `token.NoPos` are now constructed only
at the Go AST boundary. Oracle coverage exposed and then fixed the non-string
literal import-path diagnostic gap in a separate behavior commit. Detailed fit
notes are in
`../docs/sketch/ja/2026-12-05-goparser-import-spec-modernization.md`.

## Progress toward the full experiment

| Area | State | Notes |
| --- | --- | --- |
| Stage 1: faithful `go/ast` port | Done | Stacked PR #459 |
| Stage 2: idiomatic core | Done | Stacked PR #460; core sums, `Option` boundaries, positions/filter/merge/walk, and the first conversion adapter are in place |
| Stage 3: tree-shaped modernization | Done | Stacked PR #462; traversal is tree-shaped and deterministic for packages, filtering is pure, and merge uses typed options |
| Stage 4: final oracle audit | Done for the supported AST surface | Real-file corpus now checks preorder order, `Pos`/`End`, and exported syntax fields after round-trip; filtering, merging, comments, printing, and import sorting also have Go oracle coverage |
| Parser rewrite | Scanner core oracle passed; initial declaration grammar oracle passed | Conditional on the AST boundary stabilizing; parser work continues above stacked PR #462 and scanner PR #463 |

## Parser dependency inventory

Initial scope is `ParseFile` / `ParseExprFrom`-equivalent behavior with object
resolution always skipped. `ParseDir`, `parser.ParseExpr` convenience wrappers,
`Trace`, exact `scanner.ErrorList` API compatibility, and `resolver.go` are outside
the first parser layer. `resolver.go` is unnecessary for this scope because the
supported AST surface already excludes object-resolution fields and Go only calls
it when `SkipObjectResolution` is unset.

| Dependency | Needed by | Initial boundary |
| --- | --- | --- |
| `token.Token` constants, `String`, precedence, literal/operator/keyword predicates, `Lookup` | scanner and parser grammar | use `import go "go/token"` initially rather than porting the enum |
| `token.Pos` arithmetic and `token.NoPos` | all syntax nodes | already used by the AST core through Go interop |
| `token.File` line table | scanner positions, newline registration, line directives, error positions | keep as a narrow Go interop object using `Name`/`Size`/`Pos`/`Offset`/`Position`/`AddLine`/`AddLineColumnInfo` |
| `token.FileSet` | public `ParseFile`/`ParseExprFrom` entrypoints only | adapter boundary; not part of the Gom parser core |
| `token` red-black tree and serialization | `FileSet` internals and persistence | out of scope |
| scanner input loop (`next`, `peek`, offsets, UTF-8/BOM validation) | all scanning | port to Gom scanner state |
| comments, CR stripping, `//line`/`//go:line` directives | scanning and parser comments | port, with line-table mutation confined to `token.File` |
| number/rune/string literal scanning, identifier Unicode rules, semicolon insertion | scanning | port and oracle as `(pos, tok, lit)` sequences |
| scanner error accumulation/sorting | parser diagnostics | represent errors as Gom values first; exact `scanner.ErrorList` compatibility is adapter work |
| parser token/comment lookahead, expectations, synchronization, nest limit | all parsing | port after scanner; bailout panic becomes explicit parser state or a controlled boundary behavior |
| declaration/expression/statement/type-parameter grammar | `ParseFile` and `ParseExprFrom` | port incrementally in that order, then comments and error recovery |
| `go/build/constraint` | only extracting `File.GoVersion` from `//go:build` comments | defer; not needed for initial grammar oracle |
| resolver/object resolution | deprecated `Obj`/`Scope`/`Unresolved` fields | out of scope by design |

The first oracle for the scanner compares `(pos, tok, lit)` sequences and error
positions/messages with Go's scanner over the same `token.File` line-table
implementation. The initial `goparser/scanner` port now passes that
oracle for handwritten operator/literal/comment cases, malformed-input cases,
CR stripping, line directives, invalid UTF-8/UTF-16 BOM input, `ScanComments`
disabled scanning, and 25 non-test files up to 100KiB from GOROOT's `go/ast`,
`go/parser`, `go/scanner`, and `go/token` packages. The exact mutable
`scanner.Scanner`/`scanner.ErrorList` API is still an adapter concern rather
than this value-oriented core. Parser output should reuse the existing adapter
oracle: `go/parser` output converted with `FromGoNode` and compared by preorder
order, `Pos`/`End`, and exported syntax fields.

The first `goparser/parser` increment now covers the package clause,
single and parenthesized import declarations, const/var declarations, simple
non-generic type declarations and aliases, qualified and instantiated type
names, array/pointer/map/channel/parenthesized types, struct types with named
and embedded fields, function types with named/unnamed/grouped/variadic
parameters and results, interface types with methods and basic embedded type
terms, identifier/basic-literal/parenthesized/unary/binary expressions,
selector/type assertion/index/slice/index-list/call suffixes, variadic call
ellipses, pointer dereference expressions, composite literals including nested
and key-value elements, function declarations and methods, function literals,
blocks, return/branch statements, local const/var/type declarations, expression
and assignment statements, send/inc-dec statements, empty statements, labeled
statements, `if` statements, classic and condition-only `for` statements, range
statements, expression/type switches, select statements, receive expressions,
`go`/`defer` statements, type parameter declarations on type and function
declarations, type-set constraints with approximation/union terms, comment
collection plus lead/line comment association for files, declarations, specs,
and struct/interface fields, public `ParseExpr`-equivalent parsing, and
semicolon consumption. Control-flow headers
use an `expr_lev`-style parser state so composite literal braces are not
confused with statement blocks, while expression nesting increments that level
inside parentheses, call arguments, composite literal elements, and function
literal bodies. Its oracle test converts the Gom AST through `ToGoNode` and
compares the complete `go/ast.File` with stdlib `go/parser` under
`SkipObjectResolution|ParseComments` for 139 valid-input cases; `ParseExpr` has
eight additional oracle cases. Initial error recovery is in place: operand,
statement, and declaration error paths synchronize through an
`advance`-equivalent with `stmtStart`/`declStart` token sets and Go's
`syncPos`/`syncCnt` progress protection, and invalid-input cases compare
the complete recovered partial `go/ast.File` by deep equality. The real-Go
corpus oracle parses 24 valid non-test files up to 100KiB from GOROOT's
`go/ast`, `go/parser`, `go/scanner`, and `go/token` packages (including valid
`testdata` fixtures, with one intentionally invalid fixture skipped) and
compares complete `go/ast.File` deep equality including `File.GoVersion`
extracted from `//go:build` constraints. Go's `nestLev` limit is also in
place: the parser tracks the same entry points and iterative primary/binary
nesting counts with explicit state rather than panic/recover, emits
`exceeded max nesting depth` at the Go position, stops advancing after the
bailout, returns the empty recovery `File` shape for `ParseFile`, and uses
`Option` for the `ParseExpr` result because the Go API returns a nil
expression after bailout. Nesting oracle cases cover the below-limit
boundary, deep parentheses, flat binary and selector chains, nested composite
literals, and the empty-file bailout result. Type/parameter/spec error recovery is also in place for the main invalid
shapes: missing types in type specs and embedded struct/interface terms,
invalid parameter tokens, missing parameter names/types, distributed blank
names and `BadExpr` repair, invalid ellipses in parameter/result lists, and
missing type-parameter constraints. These cases preserve Go's recovered AST
shape while emitting the corresponding parser error. Parser diagnostics now
use Go's `errorExpected` formatting for the implemented error paths, including
literal/newline/token rendering, missing-comma diagnostics, and exact
line/column positions in the invalid-input oracle. Default-mode duplicate
suppression on a line and bailout-style error capping are also in place: the
oracle reproduces Go's 11 recorded errors for a 20-error declaration stream.
Exact `parser.Mode` support is now in place for the implemented parser surface.
The public parser API takes an explicit `Mode` argument represented as
`type alias Mode = Int` plus exported bit constants, combined with `|||` and
tested with `&&&`. This mirrors Go's bit-flag mode exactly and avoids a closed
ADT or options record encoding every combination of independent flags. A later
idiomatic layer can wrap the flags in a narrower Gom-facing API if the
experiment shows that bit manipulation is too easy to misuse. Implemented mode
behavior covers `PackageClauseOnly`, `ImportsOnly`, `ParseComments`,
`DeclarationErrors` for the invalid `_` package name, and `AllErrors` control
of same-line suppression/error capping. Comments are skipped in the scanner
lookahead when `ParseComments` is unset, while `//go:build` version extraction
still runs. Scanner and parser errors are merged in event order for suppression
and capping, then sorted with Go's `scanner.ErrorList` ordering. Mode oracle
coverage compares complete ASTs and exact error positions/messages for comment
retention, package/import truncation, declaration errors, all-errors behavior,
and scanner/parser error interleaving in `ParseExpr`. `Trace` and
object-resolution modes remain outside this layer; `SkipObjectResolution` is
effectively always true because object resolution is outside the supported AST
surface.

The first less-common error-path audit is also in place. Exact recovered AST
and diagnostic position/message oracle cases now cover `1 expression`, `1 or 2
expressions`, `at most 2 expressions`, empty/missing-comma type argument lists,
assignment expressions in if/for/switch guards, `=` in a type-switch guard,
missing if conditions, newline-before-block if headers, select send/receive
expression-count recovery, array-length commas, empty or misplaced type
parameters, 3-index slice missing indices, and semicolon/newline before function
bodies.
The upstream short-test audit is now complete for the syntax-parser scope:
all 100 valid and 66 invalid programs from GOROOT `go/parser/short_test.go`
are compared by complete recovered AST and exact error position/message
sequences under `DeclarationErrors | AllErrors`. That audit exposed missing
`exprLev` increments inside index expressions and array lengths; bracketed
subexpressions now follow upstream behavior, so composite literals nested in
brackets parse correctly in control clauses.

## Parser idiomatic refactor (stage 2)

The parser now has a separate idiomatic-refactor layer. The first type-level
increments replace primitive encodings with domain alternatives: simple
statement parsing modes/results are sum types rather than integer modes plus a
boolean, parser comment slots use `Option` internally rather than nil comment
sentinels, and for headers distinguish classic three-part headers from range
headers as a sum type. The continuation structures switch headers as explicit
initializer/guard values with a closed expression-vs-type-switch guard
classification, and splits raw parameter-declaration alternatives from the
narrowed named-parameter form used after type distribution. Follow-up
increments distinguish parser bailout causes as a sum type, keep if-header
semicolon position/spelling as an optional record, remove nil-as-absence from
qualified-ident parsing, and keep type-spec type parameters/assignment positions
as `Option` until the Go-shaped AST boundary. Later increments close type-name
extraction alternatives, use `Option` for call ellipses and parameter error
positions, and replace ellipsis/parameter-list mode booleans with small sum
types. Each increment is oracle-checked at 259 tests passing / 1 skipped.

## Parser modernization (stage 3)

The first broad control-flow rewrite removes the unary-`range` assignment
encoding. Range clauses are now parser-internal syntax: `RangeClause` carries a
closed `RangeBinding`, the range position, and the target expression directly;
`RangeAssignment` separates assign from define; key/value/excess LHS shapes are
closed alternatives; and the bare-range `token.NoPos` / `token.ILLEGAL` pair is
created only at the Go-shaped `ast.RangeStmt` boundary. Simple statement parsing
now exposes the shared consumed prefix as `SimpleStmtStart`, so ordinary simple
statements and range-or-simple parsing no longer duplicate the assignment-start
branch. `ExprList1` also makes the parser's nonempty expression-list invariant
available where range LHS arity is classified.

Behavior and diagnostics are intended to be unchanged. The original range
oracle remained 259 run / 0 failed / 1 skipped, including the invalid
`for a, b, c := range xs` recovery case. Follow-up cleanup split temporary
simple-statement result variables and made complex `match` scrutinees read as
named locals in separate appearance-only commits.

Stacked follow-up increments have broadened the same modernization pattern.
Type assertions carry parser-internal witnesses instead of requiring consumers
to recognize `ast.TypeAssertExpr.type_ = None`; simple statements, select comm
clauses, switch case clauses, value-spec tails, import specs, and parameter
lists now have closed parser-internal alternatives before Go-shaped AST
lowering. Control-flow guards consume internal simple-statement trees rather
than decoding fake AST statements. Import path recovery also fixed the
non-string literal diagnostic in a separate behavior commit. The current
oracle is 500 run / 0 failed / 1 skipped. Parameter-list parsing now keeps
absent, parenthesized, and single-result shapes distinct until the boundary
creates nil `FieldList` or `NoPos` parentheses for Go AST compatibility.
Struct field parsing closes named/embedded/invalid field shapes and the
shared array-type-vs-type-instance ambiguity before AST lowering, with field
tag absence represented as `Option` internally. Function declarations now keep
receiver, type-parameter, and body presence as `Option` until the boundary,
avoiding a provisional nil-type-parameter `FuncType` copy. Composite
literal suffix recognition now carries root-shape and parenthesization witnesses
instead of unparenthesizing and decoding `ast.Expr`; this also fixed Go's
`cannot parenthesize type in composite literal` diagnostic gap. Channel type
reassociation now carries direction and nested channel roots as parser-internal
witnesses instead of decoding `ast.ChanType` direction integers again. Interface
fields now separate method specs from embedded type elements before creating
Go-shaped `ast.Field`; this also fixed union tails after identifier-starting
embedded types in a separate behavior commit; the same interface work also
restored the `interface method must have no type parameters` diagnostic.
Generic declarations now distinguish parenthesized groups from single specs
before the Go-shaped `ast.GenDecl` boundary creates `NoPos` parentheses.
Go/defer call checking now consumes a root call witness rather than decoding
`ast.ExprCall`; parenthesized call recovery and go/defer diagnostic text now
match Go. Identifier-root recognition for labels and interface method type
parameters now uses an identifier witness instead of decoding `ast.ExprIdent`.
Parameter ellipsis validation now keeps regular and ellipsis types as a
parser-internal sum until the AST boundary instead of decoding `ast.ExprEllipsis`.
Three-index slice recovery now also matches Go's missing middle/final index
diagnostics and BadExpr positions. Empty type-parameter lists are now
parser-internal absence, and function-type type parameters now match Go's
diagnostics. Array-length comma recovery now also matches Go. Detailed fit
notes are in `../docs/sketch/ja/2026-12-05-goparser-array-comma.md`.
Function-body semicolon/newline recovery is covered in
`../docs/sketch/ja/2026-12-05-goparser-func-body-semicolon.md`. Go/defer
BadExpr suppression now uses an unparenthesized-bad witness rather than decoding
`ast.ExprBad`; see `../docs/sketch/ja/2026-12-05-goparser-bad-unparen-witness.md`.
Labeled-statement semicolon handling now consumes the internal simple-statement
tree directly; see `../docs/sketch/ja/2026-12-05-goparser-label-tree-semicolon.md`.
Type-parameter extraction now uses a compressed parser-internal expression-shape
witness rather than decoding `ast.Expr`; upstream array-length-vs-type-parameter
heuristic cases are oracle-covered. See
`../docs/sketch/ja/2026-12-05-goparser-typeparam-witness.md`.
The type-element witness in that heuristic is now closed as `TypeElemWitness`,
removing redundant left-operand state and Bool payloads from `TypeParamShape`;
see `../docs/sketch/ja/2026-12-06-goparser-typeelem-witness.md`.
The GOROOT `.go2` generic corpus is now oracle-covered as well. That audit fixed
array-first union constraints, array/type-instance ambiguity after extracted
type-parameter names, nameless type-set constraint recovery, and array-field
trailing-comma recovery; `tparams.go2` now reaches the same error-cap bailout
shape as Go. See `../docs/sketch/ja/2026-12-06-goparser-go2-corpus.md`.
Composite literal head positions are now parser-internal `Option` positions
instead of `token.NoPos` sentinels; see
`../docs/sketch/ja/2026-12-05-goparser-composite-pos-option.md`.
Error-recovery sync positions also use `Option` rather than `token.NoPos`; see
`../docs/sketch/ja/2026-12-05-goparser-sync-pos-option.md`. The position/count
pair is now further closed as a `SyncState` sum; see
`../docs/sketch/ja/2026-12-05-goparser-sync-state-sum.md`.
Qualified type names and type instances now keep their type-name root,
bracket positions, arguments, struct embedded pointer/name alternatives, and
interface embedded union tails as parser-internal trees before AST lowering.
Empty type-argument-list BadExprs and union left associativity are created only
at the Go-shaped boundary. Struct/interface embedded malformed type-argument
oracle coverage now distinguishes unqualified `T[]` array recovery from
qualified `pkg.T[]` type-instance diagnostics. See
`../docs/sketch/ja/2026-12-05-goparser-type-instance-tree.md`.
Composite literal heads now keep root parenthesization and required type-like
head positions as a closed witness rather than parallel Bool/Option fields.
Interface embedded terms and type-set roots also carry qualified type-instance
roots through tilde and union parsing before AST lowering. See
`../docs/sketch/ja/2026-12-05-goparser-root-witnesses.md`.
If-header missing-condition recovery is now a parser-internal shape, with the
Go-shaped BadExpr created only at the statement boundary; see
`../docs/sketch/ja/2026-12-05-goparser-if-header-shape.md`.
Expression root-only witnesses are now closed as `ExprRootWitness` rather than
parallel `Option`/`Bool` fields, while type assertions, channel types, calls,
identifiers, and unparenthesized-bad recovery keep their existing oracle
behavior. The same update removes the generated-Go name collision warning and
pins runtime resolution in `scripts/check-goparser.sh` to the compiler commit
instead of a stale module-proxy `@main`; see
`../docs/sketch/ja/2026-12-05-goparser-expr-root-witness.md`.
Channel type reassociation now rewrites only the parser-internal nested tree:
`ChanTypeValue` closes ordinary leaf expressions from nested channel roots, and
`parsed_chan_type_boundary` is the single Go-shaped AST lowering point. Type
assertions likewise construct `TypeAssertion` first and create the Go-shaped
`type_ = None` representation only through `type_assertion_boundary`. The
broader eager-expression audit is recorded in
`../docs/sketch/ja/2026-12-05-goparser-eager-expr-boundary.md`.
Upstream `parser.inRhs` is now represented as parser-internal `RhsContext`:
RHS entry points temporarily select `RhsContextInside`, while simple-statement
LHS parsing explicitly returns to `RhsContextOutside`. In RHS positions an
assignment token is consumed as an erroneous equality operator through
`expect`, so the recovered AST and `expected '==', found '='` diagnostic match
Go. Composite literal elements do not newly enter RHS, matching upstream
`parseValue`; they only inherit the surrounding context. See
`../docs/sketch/ja/2026-12-06-goparser-rhs-context.md`.
The upstream-toolchain recheck against `podhmo/gom` `343144db` originally found
the `.gomi` dependency closure issue unresolved. The `1589eb7` refresh later
confirmed the accepted suppression/repair direction is implemented: invalid
public drafts are omitted with W0007 and exact private claims can be repaired
with `gom info --repair-private`. The `15957dda` sync is guide-only. See
`../docs/sketch/ja/2026-12-06-goparser-main343144-recheck.md`,
`../docs/sketch/ja/2026-12-06-goparser-main1589-recheck.md`, and
`../docs/sketch/ja/2026-12-06-goparser-main15957-sync.md`.
The type-parameter-list recovery gap exposed by `type T [x = y]int` is now
closed: the after-first parameter-list loop uses the same inserted-comma
recovery as upstream, and default/`AllErrors` diagnostics plus the recovered
AST match Go. See
`../docs/sketch/ja/2026-12-06-goparser-typeparam-list-recovery.md`.
Empty index recovery now also matches Go: `items[] = false` produces the
zero-width BadExpr index shape without follow-on EOF cascade diagnostics. The
seven upstream `.src` parser error-recovery corpus files are oracle-covered.
See `../docs/sketch/ja/2026-12-06-goparser-empty-index-recovery.md`.
The upstream parse-depth table has been structurally audited, and four
previously unmirrored cases now have exact generated-input coverage: nested
array types, nested if statements, nested else-if chains, and nested switch
statements compare complete `go/ast` trees and exact bailout diagnostics in
both below-limit and over-limit forms. The switch work also fixed statement
list iteration after a nesting bailout so the parser unwinds instead of
repeating a non-consuming bad statement at the same token. The remaining 40
generated formats are still coverage gaps rather than verified behavior; see
`../docs/sketch/ja/2026-12-06-goparser-parse-depth-audit.md`,
`../docs/sketch/ja/2026-12-06-goparser-if-depth-oracle.md`,
`../docs/sketch/ja/2026-12-06-goparser-ifelse-depth-oracle.md`, and
`../docs/sketch/ja/2026-12-06-goparser-switch-depth-oracle.md`.

## Experiment completeness audit

The supported AST surface has passed its final Go-oracle audit. Object-resolution compatibility remains intentionally outside the syntax-tree adapter. The parser rewrite has also reached its audited scope: milestones 1-4 are complete, and milestone 5 is a standing boundary constraint whose current inventory is documented below rather than a remaining implementation task.

Parser rewrite milestones:

1. Done: inventory which parts of `go/scanner`, `go/parser`, and `go/token` are required rather than assuming a full port. Evidence: the dependency inventory above.
2. Done: scanner primitives needed by the parser are oracle-covered for positions, literals, comments, errors, semicolon insertion, line directives, malformed input, and real Go corpus files. Evidence: `scanner/oracle_test.go`; `token.Token`/`token.Pos`/`token.File` remain narrow Go interop dependencies.
3. Done for the audited syntax-parser scope: declarations, expressions, statements, comments, generics, parser modes, nesting bailout, and error recovery. Evidence: the handwritten valid/error oracle cases in `parser/oracle_test.go`, all 100 valid and 66 invalid programs extracted from upstream `go/parser/short_test.go`, all 15 upstream `.go2` files under the upstream error-test mode, all 7 upstream `.src` error-corpus files, 33 syntax regression cases derived from upstream `parser_test.go`, exact upstream parse-depth generated-input oracles for nested array types, nested if statements, nested else-if chains, and nested switch statements, and 24 valid real GOROOT files with one intentionally invalid fixture skipped in `parser/corpus_test.go`. This is a claim about the current upstream grammar/error corpora in scope, not a claim that every future upstream regression test is mirrored verbatim. The remaining upstream parse-depth formats are inventoried as open coverage in `../docs/sketch/ja/2026-12-06-goparser-parse-depth-audit.md` rather than counted as verified.
4. Done: parser output is compared against `go/parser` through the reverse adapter. The implemented oracle is stronger than the original preorder/selected-field plan: valid, recovered, truncated, mode-matrix, corpus, and `ParseExpr` outputs compare complete `go/ast` trees by structural equality, and invalid inputs also compare exact error positions and messages.
5. Ongoing boundary constraint: mutation-heavy or FileSet-heavy behavior stays outside the idiomatic core unless the core representation can express it idiomatically. Current inventory: the `.gom` scanner/parser API receives a caller-owned `token.File` rather than a `token.FileSet`; scanner/parser state mutation is local `Ref` state; the only shared mutable Go object required by the core is the narrow `token.File` line table through `AddLine`/`AddLineColumnInfo`; object-resolution fields (`Obj`, `Scope`, `Unresolved`) are dropped explicitly at the adapter boundary; FileSet-dependent printing, comment maps, and import sorting live in `adapter/compat.go`; `ParseDir`, `Trace`, resolver/object resolution, `token.FileSet` internals, and exact mutable `scanner.Scanner`/`scanner.ErrorList` compatibility remain outside this layer. This constraint is satisfied when those ownership boundaries stay explicit; it does not require eliminating local parser/scanner `Ref` state or the narrow `token.File` dependency.

Resolved design decisions:

- `NodePackage` uses deterministic filename ordering as an intentional modernization rather than Go's unstable map traversal order
- filtering is a pure rebuild API in the idiomatic core
- object-resolution fields remain outside the syntax-tree adapter; exact deprecated object-resolution compatibility is not part of this layer
