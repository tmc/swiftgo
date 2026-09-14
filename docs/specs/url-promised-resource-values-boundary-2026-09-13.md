# URL promised resource values boundary

`Foundation.URL.promisedItemResourceValues(forKeys:)` has a direct symbol:

```
$s10Foundation3URLV26promisedItemResourceValues7forKeysAA011URLResourceF0VShySo16NSURLResourceKeyaG_tKF
```

The current Foundation census records the exact identity
`Foundation.URL.promisedItemResourceValues:forKeys=Swift.Set<Foundation.URLResourceKey>#false->Foundation.URLResourceValues`
as `receiver method is ambiguous or unsupported`. That refusal is separate
from the two `URL` mutators whose receiver storage is `inout`.

Its SIL shape is an indirect resilient `URLResourceValues` result, a
`Set<NSURLResourceKey>` argument, resilient `URL` self, and a throwing error
register. The existing optional `Set<URLResourceKey>` helper is independently
balanced, but composing that helper with the shared resource-values emitter is
not sufficient.

The native control on the pinned SDK is:

```
/etc/hosts:ok dir=Optional(false) regular=Optional(true)
/definitely/missing/swiftgo-url:error NSCocoaErrorDomain Code=260
```

The source for the first row constructs the same two-key set used by the Go
resource lookup control. The result is populated on an existing file and the
call throws for a missing path; neither case is a nil-only placeholder.

An earlier experimental probe was described as using the existing resource
lookup emitter, but that generated source is not retained in the repository
and the current generator rejects this name. It therefore is not a
reproducible differential result and is not credited as a binding. The
candidate route must still prove the result-field and throwing-call recipe:
Foundation returns populated `isDirectory` and `isRegularFile` values for a
file, and the native missing-path case throws. A future probe must preserve
its generated source, exact symbol call, and both differential rows before
this route can be admitted.

The census refusal remains. Admission requires matching native semantics for
promised resources, nil/error behavior, indirect-result destruction, and
retained-result recovery; the existing `resourceValues` route is not reused as
proof.
