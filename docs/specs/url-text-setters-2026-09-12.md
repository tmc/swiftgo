# URL-family String and Int optional setters

`swiftgen/bind_member.go` admits String, String?, and Int? property setters only on Foundation.URLComponents and Foundation.URLResourceValues. The existing setter boundary remains for other receivers, scalar widths, arrays, and nominal values. The isolated slice based on b379dee reports 686 accepted and 6050 refused of 6736 declarations, compared with 668/6068 at b379dee. This adds 18 declaration identities: 15 URLComponents properties and URLResourceValues.name, volumeName, and labelNumber. URL remains 64/122 accepted; URLComponents becomes 22/45 and URLResourceValues 99/118. Across both qualified and unqualified parent keys, the family is 185/285 accepted. These admission counts are separate from the native witnesses below.

`swiftgen/foundationurl_text_setter_darwin_test.go` derives all 18 declarations from the installed Foundation interface. Its caller-side SIL test requires `@owned String` or `@owned Optional<String>` and `@inout` self for each String setter. Int? uses an unowned scalar optional argument and inout self. The native differential separately measures placement: one logical argument occupies x0/x1, with x20 pointing at the metadata-allocated resilient receiver.

`swiftgen/emit_receiver.go` creates a fresh String at +1 with swiftstring.FromUTF8 and transfers it to the consuming setter. It releases that temporary only when Plan.Execute returns an error: all Execute errors precede invocation. A successful call must not release the consumed String again. String?.none passes two zero words; an empty String remains some. Int?.none has tag one in x1; some carries the integer in x0 and tag zero. Existing Bool? spare-byte handling is unchanged.

The native witness compares 110 results with a separately compiled Swift oracle, including nil, empty, Unicode, embedded NUL, heap-backed text, repeated transitions, and valid percent-encoded values. It checks all 18 closed-receiver guards. Scheme, host, and percent-encoded properties use inputs valid for their Foundation preconditions; this slice does not convert Foundation precondition traps into Go errors. Invalid UTF-8 is rejected before transfer.

The ownership witness warms and repeats 60,000 writes through path, query, and resource name. All-zone malloc statistics report zero additional blocks in the balanced phase and 20,000 blocks for a deliberate String leak control. A separate 60,000-call phase rejects nil targets before invocation and also leaves zero blocks, checking pre-call error cleanup for String, some String?, and nil String?. The final values remain readable after the temporary Go values die. The test calls malloc_zone_statistics with a null zone because the SDK malloc.h contract sums all zones in that case; a default-zone measurement cannot see these larger allocations.

`swiftgen/foundationurl_text_setter_teeth_darwin_test.go` has a passing null control and three ordinary assertion-failing controls: Int?.none becomes zero, String?.some becomes nil, and a String setter receives an empty payload. Each completes all 110 comparisons and 18 closed guards. Crashes, build failures, skipped tests, and incomplete work are unscreened by mutationChildOutcome.

Reproduce the native and admission gates with:

```sh
TMPDIR="$HOME/tmp" go test ./swiftgen -run '^(TestFoundationURLTextSetterConventions|TestFoundationURLTextSetters|TestFoundationURLBoolSetters|TestURLSetterAdmission)$' -count=1 -v
TMPDIR="$HOME/tmp" go test -tags swiftgenmutation ./swiftgen -run '^TestFoundationURLTextSetterMutationTeeth$' -count=1 -v
```

These witnesses qualify the named URL-family setter shapes on the installed macOS arm64 SDK. They do not qualify unrelated String setters, URLQueryItem arrays, resource-key sets, optional nominal setters, concurrent mutation of one handle, or Foundation application-specific effects from merely setting URLResourceValues fields.

After integration with percent-encoding methods, optional home-directory lookup and URL equality, the default Foundation census is 693 accepted and 6043 refused. The URL family is 192/285: URL 71/122, URLComponents 22/45 and URLResourceValues 99/118.
