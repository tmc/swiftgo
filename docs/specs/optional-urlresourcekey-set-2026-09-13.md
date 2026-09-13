# Optional URL resource-key Set argument

This prerequisite adds `swifthashed.NewOptionalURLResourceKeySet([]string)`.
A nil Go slice creates Swift `Optional.none`; a non-nil empty slice creates
`Optional.some(Set())`. Other slices use the existing imported URLResourceKey
Set builder, preserving raw names and Swift deduplication. The returned owned
`Value` must be closed, including none. No generator admission changes here.

The current SDK's bookmark creation signature takes
`URL.BookmarkCreationOptions`, `Set<URLResourceKey>?`, and `URL?`, and returns
throwing Data. Its compiler caller shows an options word, one guaranteed
optional-Set word, an in-guaranteed optional-URL address, and an in-guaranteed
URL receiver address. The Data answer occupies two integer words. This is
retained in the compiler probe and checked in `TestOptionalURLResourceKeySet`.
The optional-Set convention is measured directly, not inferred from Set size.

Construction obtains `Optional<Set<URLResourceKey>>` metadata and checks its
measured eight-byte size/stride and at-most-eight-byte alignment. It calls
`NewOptionalNone` or makes a pinned VWT copy of the owned source Set and calls
`NewOptionalSomeTake`. Those helpers use the payload's single-payload witnesses
to establish the tag. There is no hardcoded nil word or spare-bit convention.
The completed optional word transfers to Value, retaining the optional type's
destroy witness. The original Set is closed independently after copying.

The named native test compiles an ordinary Swift ABI observer, differentiating
none, present-empty, a named key, and duplicate/unknown/non-ASCII/embedded-NUL
keys. It also checks caller-side SIL and LLVM for the observer and the actual
bookmark creation call. Native wrong-argument controls substitute none for
present-empty and empty for populated keys; both differ from the correct arm.
A runnable example exercises the exported constructor.

All-zone allocation controls use `malloc_zone_statistics(0, ...)` after warming
up. Repeated valid, nil, empty and invalid-UTF-8 construction/close cycles return
to zero net growth. Holding 256 populated optional Sets grows by 768 allocations;
closing them recovers to zero. Source mutations collapsing nil/empty and
omitting the original Set's close fail named semantic/allocation assertions.
Removing a proposed constructor autorelease pool did not change any outcome or
all-zone count, so that wrapper was removed. This does not remove the required
pool around the later Foundation bookmark-creation call.

The full `URL.bookmarkData(options:includingResourceValuesForKeys:relativeTo:)`
method is not admitted or executed by this slice. It still needs exact-method
binding, a meaningful raw-mask API for imported NSURLBookmarkCreationOptions,
metadata-built optional URL argument ownership, Data result ownership, a
per-call pool, native creation/resolution/file-value semantics, relative-base
lifetime cases, and full argument/error/result mutants. Options are imported
from NSURL; the SDK C header specifies NSUInteger bits 9 (minimal), 10 (suitable
for bookmark file), 11/12 (security scope), and 29 (without implicit scope).
The compiler measures their raw word here, but no Go options API is added.

This is one reusable argument prerequisite and has no automatic Foundation
census gain. The actual method remains refused until its complete native
semantics and lifecycle are independently qualified.
