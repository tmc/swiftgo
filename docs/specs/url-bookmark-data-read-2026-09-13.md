# Reading bookmark Data

This slice binds only `Foundation.URL.bookmarkData(withContentsOf:)`, emitted
as `Handle.URLBookmarkDataWithContentsOf(*URL) (*Data, error)`. It does not
require the separate bookmark-writing prerequisite. It uses the existing Data
wrapper, metadata recipe, direct-result guard, and direct-result store.

The compiler's caller establishes an `@in_guaranteed URL` address argument,
thin URL metatype, `@owned Data` result and throwing convention. LLVM returns
two integer words and takes one URL address; the thin metatype has no live
payload. `TestFoundationBookmarkReadABI` checks both SIL and LLVM against
`$s10Foundation3URLV12bookmarkData14withContentsOfAA0D0VAC_tKFZ`.

The call allocates Data storage from its metadata before entering Swift, checks
the measured 16-byte / at-most-eight-byte-alignment recipe, and transfers the
two result words only on success. Success marks the storage initialized and
returns an owned Data handle. Execution errors discard uninitialized storage.
Swift errors discard that storage, extract and release the error, and return
no Data. The whole operation runs in a thread-scoped autorelease pool. Closing
the input URL does not invalidate the returned Data.

`TestFoundationBookmarkRead` generates a package from the current SDK and runs
`TestURLBookmarkRead`, `TestDifferential`, and the runnable error-handling
example with cgo disabled. The dedicated test obtains a bookmark file from an
independent Swift producer. It compares all returned bytes with independent
Swift reading of that same file, including NUL bytes, then asks another Swift
reader to resolve the returned Data, checking target identity, stale false,
and the retained seven-byte file size. It never compares serialized bytes from
separate writes, which can differ in native Swift itself.

Missing, empty and malformed files return Swift errors. Five guards cover nil,
zero, closed and foreign URL handles and a closed library. A Swift-ABI fixture
returns Data with a counted custom deallocator and separately throws a counted
Error class; these qualify result ownership and sixteen error releases without
using C entry points. Thread-pinned loops warm up with 256 real Foundation calls, then measure
256 success calls and 256 missing-file failures through
`malloc_zone_statistics(0, ...)`, covering all malloc zones. The positive
run has zero block growth in both loops. Earlier default-zone-only measurements
also showed zero growth; those narrower receipts are retained separately. The pool-removal mutant must fail;
omitting returned Data initialization produces 512 retained all-zone blocks
on this host (the earlier default-zone-only counter saw 256). Error-release
removal independently produces 1,024 retained all-zone blocks; pool removal
produces 1,027. The complete tagged native gate passes in 183.859 seconds. A second-result-word
mutant must fail the complete-byte comparison. Thirteen admission negatives
prevent widening to other names, results, labels, modules, receiver nominals,
optional/inout/consuming arguments, or async/generic/frozen shapes.

The ordinary scalar differential and scalar handle smoke-call selectors omit
this binding. Its execution receipt is the separately generated named bookmark
read test. An execution ledger must record that test rather than infer coverage
from `TestDifferential` alone.

At base 4f26ddc, the live Foundation census changes from 704 accepted / 6032
refused to 705 / 6031. The sole changed identity is
`Foundation.URL.bookmarkData:withContentsOf=Foundation.URL#false->Foundation.Data`.
The former refusal required a readable integer property matching URL's
`fileURLWithPath` initializer; this concrete fixture supplies the independent
construction and observation that the generic integer-property oracle lacks.
No general resilient-argument or direct-Data-result rule is widened.

Still unsupported here: arbitrary URL parameters, general Data results,
optional URL/Data, consuming or inout URL, bookmark option-set composition,
bookmark-resolving initializers, and Data constructors from arbitrary bytes.
