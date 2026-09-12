# An Array of String as a result

Measured 2026-09-12 on macOS 26 (Darwin 25.6.0), arm64e, Xcode at
`/Applications/Xcode.app`, against SDK Foundation interface
sha256 `576e8b754983055486e4e0d742bc67668b9396c47aa172f9cd1e37bc5e27b298`.

## What was refused, and what the refusal was actually about

`swiftgen/shape.go` `arrayShape` admitted an Array whose element is a measured
scalar and refused a String element by name:

    array of String: each element carries its own storage and ownership, which is unmeasured inside a buffer

That sentence is accurate about what had not been watched. It is not a
statement about the Array: the buffer's own convention was already measured for
the scalar elements, and what was missing was the element, not the container.
So `Foundation.URL.pathComponents` — the one member of this interface that
answers `[Swift.String]` from a value-chain receiver — came out of the census as

    unsupported property type

## What the disassembly says

A Swift caller of the getter compiles to one integer word in x0, no indirect
result, the count read out of the buffer at +16, and the caller owning the
release:

    bl   _$s10Foundation3URLV14pathComponentsSaySSGvg
    ldr  x19, [x0, #16]
    bl   _swift_bridgeObjectRelease

`swiftgen/arraystring_shape_test.go` asserts that shape rather than describing
it: one word, integer file, element mangling `SS`, and a `[]string` Go type.

## What binds, and in which direction only

The RESULT direction. Three facts were established on darwin/arm64:

1. The element stride is the element type's own, read from its value witness
   table rather than assumed. It is 16 for String. `swiftarray.NewBuilder`
   refuses a zero stride, so a stride that failed to resolve cannot pass for
   a measurement.
2. An element is read at +0 without being consumed, and its bytes are copied
   out with `swiftstring.String.GoString`, which copies and does not release.
   The copy therefore outlives the buffer.
3. The buffer arrives at +1, so the frame that read it owes exactly one
   release, which also releases every element. `swiftarray.Value.Release` runs
   `Array<Element>`'s own destroy witness for that.

The ARGUMENT direction stays refused, and `swiftgen/shape.go`
`Generator.paramShapeOf` now carries the refusal with the same sentence
`arrayShape` used to carry, unchanged, so `cmd/sdkcensus` classifies it under
the rule already written for it. Building an Array of String means constructing
every element's storage into a buffer the callee borrows at +0, and who owns
those elements when the call returns has not been watched. Keeping the wording
identical is deliberate; rewording it would leave that classification rule
matching nothing.

The clause is load-bearing, not decorative. Without it, deleting `arrayShape`'s
refusal would silently admit a `[]string` argument whose element store writes a
Go string header into Swift's buffer. `swiftinterface.Classify` happens to
refuse such a function upstream in this SDK, so the hole would be invisible
here and would open the first time that classifier widened.
`TestArrayOfStringIsResultOnly` in `swiftgen/arraystring_shape_test.go` pins
both halves of the asymmetry.

## The observation

`TestV1FoundationURLPathComponents` in
`swiftgen/foundationurl_stringarray_teeth_darwin_test.go` generates a URL
receiver admitting `pathComponents` and only `pathComponents` as a property,
and runs the generated package against an oracle compiled by swiftc over five
paths. The comparator is the Swift compiler's own print of the components, not
a Go expectation, and that choice is forced: Foundation decomposes a file URL's
path, so what comes back is NFD and no Go-side claim about the bytes would be
right.

Every row is ABSOLUTE, which is load-bearing rather than tidy.
`URL(fileURLWithPath:)` resolves a relative path against the process's working
directory, and the Swift oracle and the Go child run in different directories,
so a relative row would compare two different values and fail for a reason that
has nothing to do with the ABI.

| row | what it is for |
| --- | --- |
| `/tmp/swiftgo-v1` | short and shallow: every component's String is held inline in the two words |
| `/usr/share/a long component name/file.txt` | a space inside a component |
| `/tmp/quo"te/leaf.dat` | a double quote, which Swift escapes inside a collection and prints bare at the top level; without this row the escape table is never exercised |
| a single component of 70 UTF-8 bytes | past the fifteen a small String holds, so the element is heap-backed and the buffer's destroy witness has real work to do |
| `/tmp/café/naïve.txt` | NFC-accented going in, NFD coming back |

Ownership is a separate gate, carried beside the generated package because what
it measures is a property of this getter and swiftgen cannot know it for an
arbitrary module. The differential is blind to it: a leaked buffer and a
released one hand Go the same five strings, so only a count can see the
difference. Measured while this was built, a loop that releases every call gets
the SAME buffer word back each time, because the allocator reuses the storage
it just freed; a loop that never releases walks the word forward by exactly
0x70 per call — a thirty-two byte header plus five sixteen-byte elements. The
gate asserts the balanced direction against a control that deliberately leaks,
so "the count did not move" is not carried alone.

## The arms that must fail, and did

Each mutates one thing the reader claims to have measured and requires the
differential to say so, screened so a build failure or a skip cannot pass for
evidence.

| arm | edit | outcome |
| --- | --- | --- |
| element stride 8 instead of the value witness table's 16 | walk the buffer from element 0 at an 8-byte stride | SEMANTIC-FAIL |
| one element short of the buffer's own count | `make([]string, n)` -> `make([]string, n-1)` | SEMANTIC-FAIL |
| result read from x1 instead of x0 | `Wrap(result.R1)` -> `Wrap(result.R2)` | SEMANTIC-FAIL |
| getter mangled for `[Int]` instead of `[String]` | `pathComponentsSaySSGvg` -> `pathComponentsSaySiGvg` | symbol not found; the differential SKIPS |

The stride arm is the one that speaks to the original refusal. Most path
components are short, so a reader that walked the buffer at eight bytes instead
of sixteen can still land on a plausible small-form String header on some rows.
Only observing that arm fail establishes that the stride is read rather than
guessed.

The symbol arm is scored differently on purpose. `SaySiG` is a well-formed
mangling of a declaration Foundation does not have, so `Open` cannot resolve it
and the package refuses to call anything. A skip exits 0, so that arm is caught
by requiring both the resolver's `symbol not found` message and the SKIP line,
never by a non-zero exit.

The null control runs before any arm is read as evidence: the unmutated package
must compare clean on both the differential and the ownership gate, or a red
arm says nothing about what the arm perturbed. The four cases are recorded in
`swiftgen/mutationmanifest_test.go`, so the untagged build fails if one is
deleted or renamed.

## Accounting

One member moved from refused to accepted:

    Foundation.URL.pathComponents.getter

In the committed Foundation package: accepted 614 -> 615, refused 6185 ->
6184. The manifest gains one route, `array` on
`github.com/tmc/swiftgo/swiftarray`, and one symbol,
`$s10Foundation3URLV14pathComponentsSaySSGvg`.

One refusal reason changed without the disposition changing.
`Foundation.RecoverableError.recoveryOptions` is `[Swift.String]` too, so the
property type stops being what refuses it; it stays refused on the accessor it
does not export, and its reason moves from `unsupported property type` to
`property accessor is unresolved or unsupported`. That is the only reason
change in the whole census, and it is the expected one: exactly the members
whose sole blocker was the shape are the members whose reason can move.

The initializer-kind population is unchanged at 186. A `var` is not an
initializer, so the repin in
`swiftgen/initializer_kind_sole_darwin_test.go` moves the accepted and refused
totals and nothing else.
