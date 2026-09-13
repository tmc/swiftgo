# URL promised resource values boundary

`Foundation.URL.promisedItemResourceValues(forKeys:)` has a direct symbol:

```
$s10Foundation3URLV26promisedItemResourceValues7forKeysAA011URLResourceF0VShySo16NSURLResourceKeyaG_tKF
```

Its SIL shape is an indirect resilient `URLResourceValues` result, a
`Set<NSURLResourceKey>` argument, resilient `URL` self, and a throwing error
register. The existing optional `Set<URLResourceKey>` helper is independently
balanced, but composing that helper with the shared resource-values emitter is
not sufficient.

The generated probe builds and its closed-receiver and ownership mutation
controls pass. Native differential rows do not: Foundation returns populated
`isDirectory` and `isRegularFile` values for a file, while the generated route
returns nil properties (`Go = nil|nil`, `Swift = false|true`). The mismatch
shows that this route needs its own result-field and throwing-call recipe.

The census refusal remains. Admission requires matching native semantics for
promised resources, nil/error behavior, indirect-result destruction, and
retained-result recovery; the existing `resourceValues` route is not reused as
proof.
