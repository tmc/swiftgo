// Package swifthashed constructs and manages Swift's hashed collections,
// Dictionary<Key, Value> and Set<Element>, from Go values and Swift value
// storage.
//
// A Swift Dictionary or Set travels across the ABI as a single integer word
// holding a tagged bridge object, so bindings pass [Value.Word] directly once
// constructed.
//
// # Convenience Constructors and Generic Builders
//
// For common built-in types ([Int], [Double], and [String]), [NewDictionary]
// and [NewSet] build collections directly from Go slices:
//
//	dict, err := swifthashed.NewDictionary(
//		swifthashed.String, swifthashed.Int,
//		[]any{"one", "two"}, []any{1, 2},
//	)
//	defer dict.Close()
//
// For arbitrary Swift types conforming to Swift.Hashable — including resilient
// structs and user-defined types — use the metadata- and witness-driven
// builders [NewDictionaryBuilder] ([DictionaryBuilder]) and [NewSetBuilder]
// ([SetBuilder]), resolving the key or element witness table with
// [HashableWitness] or [swiftruntime.Type.Conformance]. Both builders are safe
// for concurrent use.
//
// # Duplicate Keys and Elements
//
// Swift's Dictionary.init(dictionaryLiteral:) calls fatalError on duplicate
// keys rather than overwriting earlier entries. Both [NewDictionary] and
// [DictionaryBuilder.Build] reject duplicate keys before invoking Swift —
// including Unicode canonical equivalence for non-ASCII Swift.String keys and
// Swift.Hashable equality for arbitrary key types — and destroy any staged
// entries cleanly on refusal. By contrast, [NewSet] and [SetBuilder.Build]
// allow repeated elements, which Swift's Set.init(arrayLiteral:) deduplicates.
//
// # Ownership and Platform Support
//
// The zero [Value] is not usable. Every [Value] returned by [NewDictionary],
// [NewSet], [DictionaryBuilder.Build], [DictionaryBuilder.BuildFromPointers],
// [DictionaryBuilder.Wrap], [SetBuilder.Build], [SetBuilder.BuildFromPointers],
// or [SetBuilder.Wrap] is owned at +1 and must be released exactly once with
// [Value.Close], which invokes the collection's own destroy witness.
//
// Collection construction is supported on darwin/arm64. On other platforms,
// this package compiles cleanly with fail-closed stubs whose constructors
// return an error.
package swifthashed
