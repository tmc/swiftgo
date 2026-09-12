# Owned-value properties: scalar and String getters on init-less structs

Lane: owned-value-props. Branch owned-value-props-dev from main-pi-session
at 6ba5836. Commits 26da52e (mechanism, witnesses, teeth, repins) and
cccf617 (fixture ledger refreeze); this spec is the third.

## Claim

An init-less resilient struct that a call hands back is an OwnedValue.
Before this slice every property on such a type was refused under the
blanket "property accessor is unresolved or unsupported", although its
getter is the same call a receiver property makes: a symbol, self in x20,
the answer in x0 (x0/x1 for a String). This slice binds those getters as
getter-only methods on the owned value and executes them against the
value's own storage. 53 declarations across 15 frameworks reach accepted;
nothing is lost.

## Mechanism

- swiftgen/swiftgen.go:2785 — receiverBindings keeps the struct receiver
  group that built no receiver for want of an initializer in
  `g.initlessGroups`, keyed by nominal name.
- swiftgen/swiftgen.go:1187-1188 — Generate calls `g.ownedValues`, then
  the accounting post-pass `g.acceptOwnedValueProperties(res)`.
- swiftgen/valuechain.go:77 — `OwnedValue.Properties []PropertyBinding`.
- swiftgen/valuechain.go:300 — `ownedValues` fills Properties for every
  owned value that has no receiver wrapper of the same Go name.
- swiftgen/valuechain.go:376 — `ownedValueProperties` runs the existing
  `propertyBinding` over the group's properties, skips a property whose
  result is itself a value chain, and at valuechain.go:392 forces the
  binding getter-only (`HasSetter=false`, no setter plan).
- swiftgen/valuechain.go:404 — hashValue is refused by name: "owned value
  property: hashValue is seeded per process, so no oracle can witness its
  value". Go names Size, StorageBytes, Close and check are refused because
  every owned value declares them.
- swiftgen/valuechain.go:437-438 — `acceptOwnedValueProperties` walks the
  refused rows carrying the blanket reason; a KindVar row whose parent is
  an emitted owned value moves to `res.Accepted` when its getter bound
  (identity match on declIdentity), otherwise it takes an owned-value
  reason: a setter on a String or Optional property (propertyBinding
  refuses the pair before a setter could be dropped), or "the getter did
  not bind".
- swiftgen/valuechain.go:564 — `emitOwnedValueGetter` writes the same body
  emitReceiver writes for a receiver property, with `v.value.Pointer()` as
  self and `runtime.KeepAlive(v)` after the call; valuechain.go:578
  `ownedPropertiesUse` drives the swiftstring/float imports so
  emit_shape.go (another lane's file) is untouched.
- swiftgen/swiftgen.go:5529, 5693, 5918 — emitVerify emits differential
  rows and `swiftVerify<Bind><Prop>` helpers for an owned value's
  properties, through `ownedValuePropertiesFor`, exactly as it does for a
  receiver's.

Fleet constraints hold: no cgo, no generated Swift on the binding path,
no project dylib, no @_cdecl. The Swift oracles below are test-only.

## Witnesses

1. Fixture (internal/fixture/fixture.swift:3837-3847): `OvxReport`, an
   init-less struct with Int, String, Bool and Double getters weighted so
   that a self pointer one word off reads `pad = seed*1000+7` instead of
   `seed`; `ovxMakeReport(_:)` hands it back. The generated differential
   (TestDifferential in the generated package) compares each getter
   against Swift on samples 3 and -3: scratch/fx-gen-diff.log, 99 RUN,
   ok. swiftgen/owned_value_props_darwin_test.go:17
   `TestK8OwnedValueBindsItsGetters` pins the four properties, no setter,
   and the four identities in the accepted set.
2. CryptoKit (internal/cryptokit/owned_description_gate_darwin_test.go:
   47, 185, 213, 258): `Description()` of the SHA-256, SHA-384, SHA-512,
   Insecure.SHA-1 and Insecure.MD5 digests of "abc", read by the generated
   getter (internal/cryptokit/cryptokit.gen.go:2514 for SHA256Digest),
   equals what `SHA256.hash(data:).description` prints from a Swift
   program compiled on this host, and carries the published hex of the
   digest. A second read of the same value equals the first and leaves
   StorageBytes unchanged. scratch/k8-first.log: 3 RUN, all PASS; the
   Go+CryptoKit and Swift lines for all five families are byte-equal.

## Mutation teeth (registered swiftgen/mutationmanifest_test.go:794-806)

swiftgen/ownedvalue_teeth_darwin_test.go:13, 39, 64. scratch/k8-teeth.log, 10 RUN,
0 FAIL, every arm caught:

- three fixture arms: self pointer +8 on the Int, String and Double
  getters — caught by disagreement in TestDifferential;
- generator arms in a copy of the tree: `out[i].Properties = nil` and
  `pb.HasSetter = true` in valuechain.go — caught by
  TestK8OwnedValueBindsItsGetters;
- CryptoKit arms: SHA256Digest's description resolved to MD5Digest's
  symbol (a 16-byte read that stays inside the 32-byte storage, so a
  wrong answer rather than a fault) — caught by assertion; the getter
  call dropped — caught by a fault during the gate (a zero
  swiftstring.String released), which is the weaker catch and is noted
  as such.

## Measurements

Census before: ~/tmp/agent-collab/swiftgo/integration-logs/census-6ba5836.jsonl.
Census after, run on the tree of 26da52e (generator sources
swiftgen/swiftgen.go bb201e26… and swiftgen/valuechain.go b618a475…
identical at the run and at the commit; scratch/census-tree-base.txt):
scratch/census-26da52e.json / .jsonl / .txt. Script:
scratch/censusdiff.py (BLANKET at line 14; leftRefusal/lost at 53, 59);
output scratch/censusdiff-26da52e.txt.

- accepted 2791 -> 2844 in the census summary; in the jsonl rows 2776 ->
  2829. Delta +53 both ways.
- leftRefusal 188: rows refused under the blanket reason before and not so
  after.
- reachedAccepted 53, all 53 from the blanket bucket and none from
  anywhere else (gained-by-source: 53 from "property accessor is
  unresolved or unsupported").
- enteredOther 135: 105 "hashValue is seeded per process", 19 "the getter
  did not bind", 11 "a setter on a String or Optional property".
- lost 0.

By framework, the 53: Network 13, CryptoKit 8, Charts 6,
RealityFoundation 6, Foundation 4, _MapKit_SwiftUI 4, AppIntents 2,
LightweightCodeRequirements 2, TipKit 2, AppKit 1, PaperKit 1, SwiftUI 1,
SwiftUICore 1, Vision 1, WidgetKit 1. Types: String, String?, Bool, Int?,
Int64, Float, CGFloat.

Against the analyst's plan: expectedAccepted 53 is met exactly with
hashValue refused by name (the plan's 131 owned=true/probe_ok=true rows =
78 hashValue + 53 accepted). leftRefusal is 188 rather than 131 because the
post-pass also relabels rows the analyst's probe did not clear: 57 more
blanket rows on owned types now carry an owned-value reason (27 further
hashValue, 19 "did not bind", 11 setter). Those 30 non-hashValue rows are
the unfinished remainder; the 19 "did not bind" rows are String/CGFloat/
Bool getters on AppIntents, Foundation (NumberFormatStyleConfiguration.*,
Locale.Region.Category, URL.FormatStyle.*), FoundationModels,
ImagePlayground, Network.NWEndpoint.Port, PermissionKit and Vision
(NormalizedPoint/Rect), refused by propertyBinding for a reason this
slice did not carry through; a follow-up should surface that reason.

## Falsifier

- Of the analyst's 131 owned=true/probe_ok=true rows, at 26da52e none is
  still refused with the blanket string: 78 carry the hashValue reason, 53
  are accepted (scratch/censusdiff-26da52e.txt, "falsifier" section).
- SHA256Digest.Description() for "abc" equals the Swift oracle's string
  and contains ba7816bf…0015ad (scratch/k8-first.log).
- accepted moved by exactly +53, within the 131 ceiling; nothing widened.

## Pins moved (each with a comment at the site)

- internal/cryptokit/family_gate_darwin_test.go:436 k1Accepted 107 -> 115;
  :583 hashValue reason frozen at 8, accessor reason 27 -> 11; eight
  description getters added to k1AcceptedIdentities; k5/k6/k7 107 -> 115.
- swiftgen/swiftgen_darwin_test.go:651, 817 OvxMakeReport and the four
  OvxReport getters.
- SwiftUI 412 -> 413 (InterfaceOrientation.id.getter):
  framework_sole_darwin_test.go:40 and the "string" family 5 -> 6;
  let_decision_sole_darwin_test.go:40; receiver_property_sole_darwin_test.go:29;
  swiftui_first_blocker_darwin_test.go:30, :136 ("owned value property"
  27, accessor selection 132 -> 104); top_level_callable_kind_sole_darwin_test.go:34;
  initializer_kind_sole_darwin_test.go:74, 99, 123 (CryptoKit 115,
  Foundation 535, SwiftUI 413).
- lwcr_plan013_darwin_test.go:70 45 -> 47 (the two Int64 rawValue getters).
- valuechain_movement_darwin_test.go:32, 299 ownedDescriptionValueChainGains, 115.
- receiver_property_sole_darwin_test.go:98 the counterfactual's owned-value
  refinements of the accessor blocker (4 setter, 5 did-not-bind) counted
  under the blanket reason and pinned by name.
- swiftgen/testdata/f1/f1-closure-admission.json CryptoKit module_accepted
  107 -> 115 (SWIFTGO_F1_ADMISSION_WRITE=1).
- swiftgen/testdata/swiftfixture.ledger.json refrozen at 26da52e: total
  815 -> 821, refused 387 -> 388 (the OvxReport struct row);
  verified_at_commit at line 5, total at line 19.

## Gates

Logs under the worktree's scratch/ (see the report for the final-commit
runs): scratch/cryptokit-2.log ./internal/cryptokit 70 RUN 0 FAIL;
scratch/k8-teeth.log tagged K8 teeth 10 RUN 0 FAIL; the full ./swiftgen
run at the final commit is named in the lane report.
