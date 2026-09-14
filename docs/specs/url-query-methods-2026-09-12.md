# URL query-item methods

This slice binds URL.appending(queryItems:) and URL.append(queryItems:). Both take `[]*URLQueryItem`. A nil slice is an empty array, because these parameters are not optional. The caller retains ownership of every input item. Appending returns an independent owned URL; Append mutates the original URL. The generated Go names may gain a QueryItems suffix when other overloads bind.

`swiftgen/urlquerymethods.go` admits only the two resolved Foundation.URL extension members with the installed signature, ordinary borrowed array parameter, and the respective nonmutating URL result or mutating Void result. It refuses foreign or unresolved extensions, extension constraints/conformances, generic/frozen parents, alternative ownership, optional arrays, throwing or async calls, and selected recipes. A real probeable URLQueryItem name/value initializer and both getters must bind. Method-only recipes need no URLComponents declarations: the prerequisite check is shared with the query-array properties.

`swiftgen/urlquerymethods_darwin_test.go` compiles independent Swift callers. Optimized SIL shows a guaranteed Array<URLQueryItem> and indirectly guaranteed URL self for appending, with an indirect owned URL result. Append receives the same guaranteed array and inout URL self. Assembly places the array in x0, self in x20, and appending's result in x8. Both borrow the array, unlike the consuming URLComponents setters.

Emission uses the existing value-chain path. The qualified builder allocates native Array storage and copies every element using runtime URLQueryItem metadata and its value witness table stride. The caller releases this temporary array after success and after rejected native calls. Appending sizes and initializes result storage using URL's metadata/VWT; a rejected call discards uninitialized storage. Append passes the address of the original receiver storage. No resilient stride or layout is assumed, and there is no C shim.

The native test runs seven nil/empty/duplicate/Unicode/NUL/heap-backed rows against a separately compiled Swift oracle. For each row it compares the appended URL, the unchanged source, the first append, and a second accumulated append. It mutates and closes input item wrappers, observes the mutated URL again, closes that URL, and observes the independent appending result again. Each method rejects nil, closed and foreign elements before changing the receiver. Closed receivers reject nil array arguments. A method-only generator fixture also compiles and runs its ordinary generated differential; the query methods themselves retain the value-chain disclosure that their payload semantics are qualified by the dedicated native test.

The ownership test warms until two consecutive all-zone live-block readings settle within eight blocks, then compares two successive 3,000-cycle deltas. A retained result adds a positive derivative on every cycle; allocator arena growth decays after warm-up. It separately executes 3,000 rejected calls to each method. A deliberate 3,000-array leak must remain visible in all-zone malloc statistics. The derivative mutation arm retains every returned result and must produce equal positive deltas and a semantic failure; the clean arm reports zero deltas. Tagged controls substitute empty arrays, rotate copied elements, and omit the borrowed arrays' release. Each must complete and fail semantically; a null control must pass. Crashes, build failures, skips and incomplete runs do not count. Twenty-six declaration mutations, four ownership-accounting siblings, a selected recipe and an unprobeable prerequisite are rejected.

Reproduce:

```sh
TMPDIR="$HOME/tmp" go test ./swiftgen -run '^TestFoundationURLQueryMethods' -count=1 -v
SWIFTGO_MUTATION=1 TMPDIR="$HOME/tmp" go test ./swiftgen -run '^TestFoundationURLQueryMethodsDerivativeMutation$' -count=1 -v
TMPDIR="$HOME/tmp" go test -tags swiftgenmutation ./swiftgen -run '^TestFoundationURLQueryMethodsMutationTeeth$' -count=1 -v
```

The two additional declaration identities are Foundation.ext:URL.appending:queryItems=[Foundation.URLQueryItem]#false->Foundation.URL and Foundation.ext:URL.append:queryItems=[Foundation.URLQueryItem]#false. Optional-array method arguments and arrays of other nominal types remain refused. The two URLComponents properties and these two URL methods now have separate witnesses for their transfer/borrow/result compositions.
