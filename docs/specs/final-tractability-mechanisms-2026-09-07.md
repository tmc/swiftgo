# The final two tractability mechanisms

Independent source review of SwiftGo
`ee5b087faf594ed6d581f32dfb82e4b60c05ddb3`, after the deinitializer,
unavailable and combined emit-into-client corrections. This record supports
the two remaining IMPOSSIBLE conclusions only for the finite populations and
callable-declaration unit below. It does not certify rule rejection boundaries,
foreign-extension scope, or an absence of arbitrary symbols associated with a
type or declaration.

## Obsoleted: six actual AEIC declarations

The retained modified-accd4ef census contains six obsoleted rows, all Charts
`buildPartialBlock` functions. Joining `(framework, index)` to the retained
macOS 14.0 run touches all six, with identical full identity and kind, and all
six reach the combined emit-into-client refusal. That downstream label alone
is insufficient after the back-deployment correction.

The actual declarations were therefore inspected. The baseline summary records
SDK 26.5 at `/Applications/Xcode.app/Contents/Developer/Platforms/MacOSX.platform/Developer/SDKs/MacOSX.sdk`.
The exact Charts interface under that path was copied without scanning the SDK.
Its SHA-256 is
`0027436a686153f55fda56753cc7c8965011a0948db5b183afc4d82a16e1633b`.
Its header names Charts 4.4.4 and Apple Swift 6.3.2
`swiftlang-6.3.2.1.2`, target arm64e-apple-macos26.5.

**Source-chain limit:** the old measurement did not record an interface-file
hash. This is current source at the recorded SDK path, matched to retained
identities; historical byte identity is not established. The copied file is
now hash-pinned. Parsing this one copied file with `swiftinterface.ParseModuleFile`
at the review commit yields 988 declarations. This was pure Go parsing, with
no Classify, generation, symbol lookup, Swift build or runtime probe.

| Retained index | Parent | Parameters | Source line |
| --- | --- | --- | --- |
| 140 | AxisContentBuilder | first | 559 |
| 141 | AxisContentBuilder | accumulated, next | 567 |
| 188 | AxisMarkBuilder | first | 706 |
| 189 | AxisMarkBuilder | accumulated, next | 714 |
| 479 | ChartContentBuilder | first | 1485 |
| 480 | ChartContentBuilder | accumulated, next | 1493 |

All six parsed records match the retained full function identity, not merely a
base name. Each explicitly carries `@_alwaysEmitIntoClient` and macOS
`obsoleted: 15.0`; all are public static functions. No selected record carries
`@backDeployed` (zero of six inspected). This establishes the affirmative AEIC
attribute for this source-matched population instead of inferring it from the
lossy refusal.

At retained Swift source `0b01a01b4eac3d56c2c29d4686fb191762d0d2b7`,
`lib/AST/Decl.cpp:2374-2379,2403-2405` recognizes AEIC implementation export;
`lib/SIL/IR/SILDeclRef.cpp:569-577` applies the always-client linkage limit to
these function entities; lines 759-775 assign PublicNonABI for a public AEIC
function, or Shared if an earlier forced-static-dispatch path applies.
`lib/IRGen/GenDecl.cpp:2354-2362` gives those definitions hidden visibility.
These are positive linkage operations, not a failed export search. No compiler
test was run. The compiler source pin is source evidence, not proof that its
entire tree built the shipping framework.

Under the brief's direct callable-declaration unit and ban on generated Swift
on the binding path, these six source-matched AEIC declarations retain the
IMPOSSIBLE conclusion. Availability metadata alone does not prove removal of
an ABI symbol. Nor does the corrected combined emit-into-client class prove
impossibility. The six actual AEIC attributes supply the missing premise.
This is not a verdict about translating body semantics into another language,
calling unrelated helpers or hidden addresses, or all future obsoleted rows.

## Not-a-callable: the complete nominal-row population

The exact refusal predicate selects 3,777 retained rows: 2,892 structs,
510 enums and 375 classes. There are zero function/init/property/subscript
kinds among all 3,777 selected rows. A complete join to the target-14.0 file
matches all 3,777 unique `(framework, index)` keys with identical identity,
kind and refusal. No member-to-parent name heuristic is used as evidence.

At the review source, `swiftgen/swiftgen.go@b6bc5fb79112:2053-2060,2081-2085` recognizes
nominal kinds and emits the refusal. The generic fallback at line 2099 means
the string alone is not an eternal proof about future kinds; this conclusion
rests on the complete finite kind enumeration. The generator processes
individual declaration indices at lines 977-989, and the census writes the
corresponding parsed declaration for every accepted/refused index at
`cmd/sdkcensus/main.go:310-334`. Members therefore remain separate declaration
rows; refusing a nominal row does not remove its members from the census.

For the direct callable-declaration unit, these nominal declarations have no
function call to bind. Their IMPOSSIBLE conclusion is valid in that unit.
This does not deny callable metadata accessors, constructors, member functions,
value representation work or type support; those are distinct entities or
capabilities. No permanent impossibility of supporting the types is asserted.

## Reproduction and controls

Baseline detail SHA-256:
`70e6cc4112e4553afe81735b22b9674b49f6d0fa0a903b0eb57e78242dcbc15c`.
Target-14.0 detail SHA-256:
`95bef62e1ede363b68d23b7c82cb7a9cf664320d0dda18507ef508b812979a0d`.
Both files have 50,694 uniquely keyed rows. The baseline contains 47,824
refusals and 3,626 reasons; excluding 1,696 foreign-extension rows opaquely
leaves 46,128 refusals and 3,439 reasons. Foreign scope remains unresolved.
These are retained modified-accd4ef measurements, not clean-review-commit
census totals. The 3,777 type and six obsolete joins are finite, nonzero and
complete within those artifacts.

Artifacts are in `~/tmp/agent-collab/swiftgo/final-mechanisms-20260907-075355/`.
`parsecharts.go` imports the pinned archive's parser and writes the copied
file's complete declarations; `source-evidence.py` verifies source Git objects
and retains hashed excerpts. No SDK directory walk is performed.

```sh
# From an archive of ee5b087faf594ed6d581f32dfb82e4b60c05ddb3:
GOMAXPROCS=4 GOWORK=off go run ../parsecharts.go ../Charts.swiftinterface > ../Charts-parsed.json
python3 scripts/verify-final-tractability.py \
  "$HOME/tmp/claude-p0/census-detail-accd4ef.jsonl" \
  "$HOME/tmp/claude-p0/census-detail-t140.jsonl" \
  ../Charts.swiftinterface ../Charts-parsed.json
```

The verifier validates the three input hashes, exact populations, unique keys,
all selected identities/kinds, and positive AEIC and availability attributes.
Parsed JSON is a derived artifact, not independently authoritative: regenerate
it with the pinned parser and copied source before relying on its contents.
The successful result is `green.json`. Five isolated in-memory input mutations
were personally observed exiting nonzero: nominal kind changed to func,
missing target join, missing AEIC attribute, changed function parameter identity,
and empty parsed source. Their outputs are in `mutations.json`. Original input
files were never mutated; rerunning the original inputs produced
`restored.json`, byte-identical to green. There were no Go test runs or
production changes to validate here. No Classify or rule-control audit, new
Swift build, runtime probe, SDK scan, generated fixture change or shared edit
was performed by the reviewer.

## Errata — 2026-09-11, swiftgen.go split

[CORRECTED] Citations above name line positions in `swiftgen/swiftgen.go`
that the 2026-09-11 split of that file moved into other files of the same
package. See `docs/specs/swiftgen-split-errata-2026-09-11.md` for the complete mapping
and the status of each cited line range. The original record is preserved
above.
