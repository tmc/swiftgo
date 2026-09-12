# A failable initializer with more than one parameter — measurement record

Date: 2026-09-12. Branch main, parent dca3dd0 "cmd/swiftgo: make
-failableinits repeatable". Host m4max.local, macOS 26.6.2 (25G83), arm64.
Swift 6.3.3 (swiftlang-6.3.3.1.3), SDK MacOSX 26.5 (25F70), target
arm64-apple-macosx26.0.

## Where the refusal came from

A failable initializer is admitted only by name, and only if its shape has
been measured. The shape clause read

	// Measured contract: exactly 1 non-inout, non-escaping, __shared String param.
	if len(d.Params) != 1 {
		return false
	}

so `Foundation.URL.init?(string:encodingInvalidCharacters:)` was refused for
having two parameters, whatever its identity list said. The clause is quoted as
it stood at dca3dd0 and carries no citation, because this record replaces it and
the lines it occupied now hold the rule below.

Two things were wrong at once, and only one of them was this one. The CLI
could not express that identity either: `-failableinits` was comma-separated
and a declaration identity spells its parameter list, so the identity arrived
as two fragments that named nothing, silently. dca3dd0 fixed the flag. Fixing
the flag alone bound nothing, because this clause still refused the shape.

## What was measured

Foundation prints the two initializers adjacently:

	public init?(string: __shared Swift.String, encodingInvalidCharacters: Swift.Bool)
	public init(fileURLWithPath path: __shared Swift.String, isDirectory: Swift.Bool)

The parser gives them the same parameter shape down to the annotations —
`__shared` on the String, bare on the Bool — and the second has been bound and
differentially verified since V1. So `(String, Bool)` placement was already
measured, and `init?(string:)` had measured the Optional return. What was not
observed was the intersection.

`TestV1FoundationURLFailableTwoParameters` observes it
[READ swiftgen/foundationurl_failable_teeth_darwin_test.go:40]. It generates a URL
receiver admitting *only* the two-parameter initializer, so the receiver has no
one-parameter initializer to fall back on and the differential cannot pass by
exercising the shape that was already measured. It then pins the mangled symbol

	$s10Foundation3URLV6string25encodingInvalidCharactersACSgSSh_SbtcfC

which names both labels and both parameter types, so an admission of the
one-parameter initializer instead would not match.

The oracle is the generated differential: 48 URL cases, each constructing the
receiver in Swift and in Go over the same argument schedule and comparing every
bound property. The schedule varies the Bool, which the test requires by
reading the generated source rather than trusting it.

## The rule

	for _, p := range d.Params {
		if p.InOut || p.Escaping {
			return false
		}
		t, ok := valueChainParamType(p.Type)
		if !ok {
			return false
		}
		want := ""
		if t == "string" {
			want = "__shared"
		}
		if p.Ownership != want {
			return false
		}
	}

[READ swiftgen/bind_receiver.go:345]

Three things are deliberate.

The predicate is `valueChainParamType` and not the wider `receiverParamType`.
The set that matters is the same one the value chain needs: types whose words
are integer words, spent in integer registers. `receiverParamType` also answers
for `Swift.Double`, which travels in the float file, and admitting one here
would place it in x0 and call that a measurement
[READ swiftgen/valuechain.go:90].

Ownership is annotation-checked, not assumed. A parameter carrying a reference
is printed `__shared`, which is +0 guaranteed: the callee does not consume it
and the caller releases after the call. A trivial parameter is printed bare,
because it has no reference to transfer. `__owned` on either would mean the
callee consumes the argument, which is not the contract the emitted call keeps.

The selection-manifest check now compares the whole label list rather than a
single label, because a two-parameter initializer has two
[READ swiftgen/bind_receiver.go:362].

## What moved

Nothing in the SDK-wide accounting. Admission is opt-in per identity and
`FailableInitializers` is empty in every committed manifest, so no ledger
counts a declaration differently on account of this rule. The movement is
visible only when a caller names an identity: generating Foundation with both
URL failable identities reports 616 accepted where one identity reports 615 and
none reports 614.

The test is built under the `swiftgenmutation` tag, because it regenerates a
package, runs a child `go test`, and applies a mutation to require the child to
fail. TestChildTestingTeethAreTagged holds that placement: the default build's
budget is the ten-minute `go test` timeout, and a mutation-bearing tooth is not
a green path the ordinary command should be paying for.

## The calibration the measurement rests on

A differential that exercises an argument is not the same as one that observes
it. The test therefore inverts the Bool on the Go side —

	if a1 {   ->   if !a1 {

— and requires the differential to fail. It does, in eleven comparisons at
once, because one sample path is `/usr/share/a long component name/file.txt`:
the spaces are invalid URL characters, so `encodingInvalidCharacters: true`
percent-encodes them and `false` returns nil. Go answering `nil` where Swift
answers `/usr/share/a%20long%20component%20name/file.txt` is the Bool arriving
in the wrong place, stated as a value.

Without that arm the passing run is consistent with the second argument never
being read at all.

## One thing the measurement does not cover

`valueChainParamType` answers for `[]byte` and `int` as well, and this rule
therefore admits a failable initializer taking them. Neither has been observed
on a failable initializer; both are integer-word placements the non-failable
initializer path has carried, which is the same argument this record replaced
with an observation for `(String, Bool)`. An identity naming such an
initializer would be admitted on the strength of that argument alone, so the
next such admission should extend the test above rather than rely on this
paragraph.
