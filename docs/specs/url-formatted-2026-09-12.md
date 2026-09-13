# URL formatted String result

The exact addition is `Foundation.ext:URL.formatted->Swift.String`: one core-family declaration, zero supporting declarations. Generic `formatted<F>(_: F) -> F.FormatOutput` remains refused. This adds no generic String-result policy.

Foundation's resolved URL extension supplies `$s10Foundation3URLV9formattedSSyF`. Native optimized SIL records `(@in_guaranteed URL) -> @owned String`; the assembly wrapper passes self in x20 and preserves the two-register String return. The existing receiver emitter copies the owned Swift String into Go and releases it. The new admission checks the exact identity and Foundation extension provenance. The exported method wraps its internal native-call helper in a same-thread autorelease pool.

The predicate excludes foreign/unknown/unresolved extensions, foreign nominal modules, conformance/where/generic extensions, frozen/generic parents, static/mutating/throwing/async methods, and any argument/result/name change. Fourteen structural controls exercise the boundary; actual generic formatted declarations are included and remain refused.

`TestURLFormatted` compiles the native convention probe and builds the generated consumer. Native Swift differentials cover a file URL with an escaped space, a relative URL, an escaped Unicode query and path, and an 800-character path. A runnable example uses the observed `https://example.com` result. A saved Go string remains usable after receiver Close; nil/zero/closed receivers and a closed handle return errors.

## Ownership measurement and its limit

Absolute zero-retention qualification failed. Existing LiveBlocks reads only the default malloc zone and misleadingly reported zero even after removal of result release. SDK malloc.h documents that malloc_zone_statistics with a null zone sums all zones. This test uses that documented all-zone counter locally; it does not change the shared runtime API.

All-zone inspection found 512 retained blocks per 256 calls with correct release. Constructor-only and AbsoluteString controls were flat, removing UTF-8 decoding did not remove growth, and per-call pools did not remove it. A standalone native Swift process stayed approximately flat. Crucially, compiled Swift loops inside the same Go process reproduced 512 blocks with native ARC, both for a borrowed Go-created URL and a URL created entirely in Swift. A compiled Swift wrapper returned the String to Go and reproduced the same baseline. Thus the remaining baseline retention is also native behavior in the qualified process. Its cause and long-run capacity remain unresolved; no absolute leak-free or bounded-cache claim is made.

The final gate compiles these independent controls at test time. All controls run on one pinned OS thread, use the same long URL text, warm once, execute 256 measured calls, and use a pool per call. The test records native borrowed URL, native-created URL, Swift wrapper with release, wrapper without release, and generated direct-call block growth. Native controls must agree within 32 blocks. Omitting wrapper result release must add 224–288 blocks. Direct-call excess above the native baseline must not exceed 32 blocks. These are measured block differences, not estimated bytes or an inferred cache subtraction.

The recorded positive run gave 512 native borrowed, 512 native-created, 512 wrapper released, 769 wrapper unreleased, and 512 direct. Removing only the generated result release gave 768 direct versus 512 native and failed the excess-retention assertion. Adding a character to the result failed native semantic comparisons. Failed builds do not count as mutation evidence. The test-only C entries and Swift wrapper are independent controls; no adapter ships in the generated API.

Evidence is under `/Users/tmc/tmp/url-formatted-evidence`, including native source/SIL/assembly, retained failed absolute-zero attempts, same-process isolation controls, and `qualified-pooled-native-baseline.log`. The initial example expectation incorrectly omitted the scheme and was corrected against native Swift. Shared generated packages, census ratchets and publication are unchanged.
