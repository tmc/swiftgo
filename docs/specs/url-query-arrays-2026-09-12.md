# URLComponents query-item arrays

This slice binds Foundation.URLComponents.queryItems and percentEncodedQueryItems. Each getter returns `[]*URLQueryItem`; each setter accepts the same type. A nil slice represents no query. A nonnil empty slice represents an empty query. Setters copy their input elements; callers retain ownership of the original wrappers. Getters return independent owned wrappers, each of which the caller must close.

`swiftgen/urlqueryarray.go` admits only these two resilient Foundation properties with exactly get/set accessors and `[Foundation.URLQueryItem]?` results. A real, probeable URLQueryItem name/value constructor and both getters must bind in the same recipe. URLComponents must have its default initializer. Selected recipes, alternative initializer selections, other nominal arrays, other optional compositions, coroutine accessors, and unsupported declaration verdicts remain refused.

Native optimized SIL identifies both getters as returning owned Optional<Array<URLQueryItem>> from an indirectly borrowed receiver. Both setters consume that optional array and mutate indirect self. The optional uses one array word: zero for none and a native nonzero empty singleton for some empty. `swiftgen/urlqueryarray_darwin_test.go` checks these conventions and executes generated code against two independently compiled Swift payload oracles.

The generated handle resolves URLQueryItem metadata and creates a swiftarray.Builder. Its runtime value witness table supplies the element stride; no resilient element layout is assumed. Before building an array, every source wrapper, handle generation, metadata identity, and the element copy witness are checked. The builder callback copies each initialized element using that witness. The witness is nonthrowing; Type.Copy's only refusals are the missing metadata/witness conditions checked before allocation. Thus no fallible operation can strand partially initialized array storage. A successful setter transfers the fresh array to Swift. A rejected native call releases it. A getter adopts the returned array, copies elements into managed values, then releases the original array. Failure cleans up any result wrappers already created.

Each property runs seven rows covering nil versus empty, duplicate names, nil versus empty values, ordering, heap-backed text, Unicode, and embedded NUL. The encoded property receives valid percent-encoded text, including Unicode and NUL encodings. Each oracle also observes URLComponents.query through an independent String result route. Source items are mutated and closed after the setter; returned wrappers remain readable after the receiver is cleared and closed. Six nil/closed/foreign argument and receiver guards per property preserve receiver state or return the required error.

Each property's ownership test warms and measures 3,000 setter/getter/destroy cycles, plus 3,000 rejected setter calls. A deliberate 3,000-array leak must be visible to all-zone malloc statistics. Tagged semantic mutants change nil to empty separately for each property, rotate element copies, omit getter-array destruction, and omit rejected-setter destruction. The null control must pass; crashes, skips, build failures, or missing completion markers do not count as semantic failures. Twenty-five admission negatives protect the qualified boundary.

Reproduce:

```sh
TMPDIR="$HOME/tmp" go test ./swiftgen -run '^TestFoundationURLQueryArray' -count=1 -v
TMPDIR="$HOME/tmp" go test -tags swiftgenmutation ./swiftgen -run '^TestFoundationURLQueryArrayMutationTeeth$' -count=1 -v
```

The two declaration identities are Foundation.URLComponents.queryItems.getter,setter and Foundation.URLComponents.percentEncodedQueryItems.getter,setter; each identity includes its newly callable setter. Generated differential rows observe the default nil/count state. The dedicated native tests above qualify payloads, writes and ownership. URL.appending(queryItems:) and append(queryItems:) remain refused pending their borrowed-array argument and receiver/result compositions. General nominal arrays remain refused. There is no C shim.
