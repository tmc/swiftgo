# A String parameter on a value-chain receiver method — measurement record

Date: 2026-09-12. Branch main, parent 48f19cb "swiftgen: repoint eleven
locators at the generated file". Host m4max.local, macOS 26.6.2 (25G83),
arm64. Swift 6.3.3 (swiftlang-6.3.3.1.3), SDK MacOSX 26.5 (25F70), target
arm64-apple-macosx26.0.

Before this slice the generator bound no receiver method that both took a
parameter and answered a resilient struct. Across Foundation's 608 accepted
declarations there was not one: `canInflect(language: String) -> Bool` bound
(a parameter, a trivial answer) and `resolvingSymlinksInPath -> URL` bound
(a resilient answer, no parameter), and nothing held both halves at once.

That is why `Foundation.URL` could take a path apart and never put one back
together. Every `deleting*` and `standardiz*` member was accepted; every
`appending*` member was refused. The refusal named no mechanism: it fell to
the blanket string at the end of `receiverMethodRefusal`,
`"receiver method is ambiguous or unsupported"`, which is the reason of last
resort and says only that no earlier arm claimed the declaration.

## Where the refusal actually came from

The ordinary receiver path cannot answer a resilient struct at all: its result
must satisfy `goType`, which knows `Swift.Int`, `Swift.Bool` and
`Swift.Double` and nothing else
([READ swiftgen/bind_member.go:417-427]). A resilient-struct answer is bound
only by the value chain, through `ownedValueFor`
([READ swiftgen/valuechain.go:264]). So a struct-returning method reaches
`valueChainMethodBinding` or it is refused.

`valueChainMethodBinding`'s parameter gate was `valueChainParamType`, and that
function was `goType` plus `UnsafeRawBufferPointer`. `goType` does not answer
for `Swift.String`. So the one path that could return the struct was the one
path that could not take the String, while the ordinary receiver path — which
admits `string` explicitly ([READ swiftgen/bind_receiver.go:1215-1237]) —
could not return the struct. Neither gate mentioned the other, and the
declaration fell through both into the blanket refusal.

The mangler was not the cause, which is worth recording because it is the
plausible guess. `MangleFunc` spells the member
`$s10Foundation3URLV22appendingPathComponentyACSSF`, and that symbol resolves
in the live Foundation image; the `y` before the result is correct.

## What was measured

The two halves of the convention were each already committed, and only their
conjunction was unmeasured:

- A String argument beside an indirect result: `planNewURLWithFileURLWithPath`
  carries the String's two words as one `ArgSpec` of `Count: 2` at register 0
  with `IndirectResult: true`, and `Self: SelfMetatype`.
- An indirect result on a receiver method:
  `planURLDeletingLastPathComponent` has `Self: SelfPointer` and
  `IndirectResult: true`, and no arguments.

The probe put them together — `Self: SelfPointer`, the String in x0/x1,
the answer through the indirect-result register into storage sized from URL's
own value witness table — on the live symbol, and read the answer back through
`URL.path`, itself an already-bound getter, so that nothing had to claim a
layout for URL:

	base := URL(fileURLWithPath: "/tmp/base")
	got  := base.appendingPathComponent("leaf.txt")
	got.path   == "/tmp/base/leaf.txt"
	got.absoluteString == "file:///tmp/base/leaf.txt"

Both answers were correct on the first call. The convention is the
initializer's with the receiver's own storage in the self register instead of
a metatype.

## The rule

[READ swiftgen/valuechain.go:90-110] `valueChainParamType` no longer delegates
to `goType`. It answers for exactly the parameter types whose words are
integer words and which have been measured on this path:
`UnsafeRawBufferPointer` as `[]byte`, `Swift.String` as `string`, `Swift.Int`
as `int`, `Swift.Bool` as `bool`. Everything else is refused.

Dropping the `goType` delegation removes `Swift.Double`, and that is a fix
rather than a narrowing. `valueChainPlacements` spends integer registers only
and stamps `Kind: KindInt` on every spec it makes, so a Double admitted here
would have been placed in x0 rather than d0 and the binding would have called
that a measurement. No accepted declaration in any of the three modules
carried one, which is why it had stayed latent.

[READ swiftgen/valuechain.go:132-170] `valueChainPlacements` gained a `string`
case: one spec of `Count: 2`, the two registers the ordinary path already
gives a String. A `[]byte` stays two specs of one word each. The distinction
is not about where the words land — both pairs are consecutive integer
registers — but about how the emitter supplies them: a `[]byte` is handed over
as two `Arg`s, a String as one `Arg` carrying count-and-flags in `Lo` and the
object in `Hi`. The register cursor now moves in whole values, so a pair
either fits in the file or spills together.

[READ swiftgen/valuechain.go:731-741] `emitValueChainMethod` gained the
matching `string` case: `swiftstring.FromUTF8`, the temporary released after
the call because a method argument is +0 guaranteed, and the two words in one
`Arg`. This is what `emitReceiverArgs` writes on the ordinary path. The Void
branch below it now picks `=` over `:=` when a String parameter has already
declared `err`.

## What moved

	Foundation   608 -> 614 accepted, 6191 -> 6185 refused, 6799 total
	SwiftUI      430 -> 431 accepted, 5740 -> 5739 refused, 6170 total
	CryptoKit    unchanged
	lost         none, in any module

The six Foundation members are the whole of URL path composition:

	URL.appendPathComponent(_:)
	URL.appendPathComponent(_:isDirectory:)
	URL.appendPathExtension(_:)
	URL.appendingPathComponent(_:) -> URL
	URL.appendingPathComponent(_:isDirectory:) -> URL
	URL.appendingPathExtension(_:) -> URL

The one SwiftUI member is `TabViewCustomization.resetSectionOrder(for:)`, a
mutating Void method whose single parameter is a String — the same shape, and
it moved off the first-blocker family "mutating self storage" (21 -> 20).

## The gate

The generated differential covers none of the six.
`valueChainUndifferentiated` excludes every value-chain method, and its reason
holds: rendering a resilient struct would be the layout claim this generator
refuses to make. That reason is sound in general and over-broad here, because
URL's answer has bound getters, so it can be rendered through another measured
binding rather than through a layout.

So the gate is outside the generated test, in the shape the comment itself
prescribes and the K2 gate over internal/cryptokit uses:
[READ example/localefacts/internal/foundation/pathcomposition_gate_darwin_test.go:211]
`TestURLPathCompositionAgreesWithSwiftAndWithFilepath` composes fifteen paths
three ways — Go+swiftgo read back through `URL.path`, Swift compiled and run
on this host, and Go's own `path/filepath`, which has never heard of
Foundation — and requires the independent leg to actually compare at least
five cases, so that the gate cannot degrade into Swift against itself. It also
requires the mutating member to land on the same string as the answering one,
which is what says the write went through the self register and was not lost
to a copy.

[READ swiftgen/valuechain_admission_test.go:209]
`TestK2ValueChainAdmitsAStringParameter` pins the placement: two integer words
at register 0, and the argument after a String at register 2.
`TestK2ValueChainRefusesEveryShapeItDidNotMeasure` keeps the other side, with
the old String row replaced by a Double row naming the float file and a
`Foundation.Data` row for a parameter that is no kind of integer word.

## One thing the gate found

Foundation does not answer the path it was given. `URL(fileURLWithPath:)` plus
`appendingPathComponent("été-日本語.txt")` answers a path whose `é` is
`U+0065 U+0301` — decomposed — where the argument carried the precomposed
`U+00E9`. Swift on this host agrees with swiftgo; `filepath.Join` does not,
because it concatenates bytes and normalizes nothing.

This is not a binding defect, and the gate pins it as a fact rather than
skipping the case: a `filepath`-shaped package over Foundation would not be
drop-in for non-ASCII paths, and the day Foundation stops decomposing, the
gate says so instead of quietly agreeing again.
