# URLQueryItem constructor and array prerequisite

A fresh census with the setter dependency reports 693 accepted and 6043 refused of 6736 Foundation declarations, up seven from 686 accepted. The newly constructible URLQueryItem has seven accepted of fourteen member rows: init(name:value:), name, value, hash(into:), hashValue, description, and debugDescription. The original URL/URLComponents/URLResourceValues denominator remains 185 accepted of 285; supporting query-item rows are counted separately.

This slice builds on the URL-family consuming setters described in `docs/specs/url-text-setters-2026-09-12.md`. It adds a narrowly admitted URLQueryItem initializer and its mutable name/value properties. It does not yet emit URLComponents.queryItems, percentEncodedQueryItems, URL.append(queryItems:), or URL.appending(queryItems:).

`swiftgen/urlqueryitem.go` admits only Foundation.URLQueryItem.init(name:value:) with a resilient struct result, a borrowed Swift.String name, and a borrowed Swift.String? value. Other nominals, ownership annotations, parameter types, generic parents, frozen types, throwing, async, failable, or extension initializers keep their prior boundaries. The general receiver parameter classifier still refuses OptionalString; the exception is confined to this initializer's nominal and spelling.

`swiftgen/urlqueryitem_darwin_test.go` verifies caller-side SIL: both constructor arguments are guaranteed, the result is indirect, and the thin metatype consumes no ordinary argument word. The two String representations occupy x0/x1 and x2/x3. The generated constructor keeps and releases both temporary owners after the call. String?.none passes two zero words. An empty value has a nonzero String object word and remains some. A failed second-argument UTF-8 conversion releases the name already built.

The name and value setters use the consuming String route: native SIL requires owned String or owned Optional<String>, and inout URLQueryItem self. The native oracle compares seven construction cases and fourteen setter transitions, with duplicate names, nil versus empty values, Unicode, embedded NUL, heap-backed text, and three closed-handle guards. The generated differential also runs, rather than relying solely on admission or emitted source. The inherited hash(into:) and hashValue routes run their deterministic-seed agreement and independent-seed disagreement controls. A separate normal Generator fixture retains only the nonoptional name property: its OptionalString parameter still declares and compiles without any optional getter, and a closed handle rejects a nil optional argument. Constructor-only receiver admission is unchanged.

The array prerequisite uses `swiftarray.NewBuilder` with Foundation.URLQueryItem metadata and its value witness table stride. Four initialized items are copied into native array storage with the element copy witness. The originals are mutated and closed; the array is retained and its first owner released; elements are then copied into independent managed values and the last array owner released. The copied values retain their original order, duplicates, names, nil/empty distinction, Unicode and NUL bytes. The installed metadata reports stride 32; no generated code assumes that number. An empty array uses the native nonzero empty singleton. This is runtime array-copy qualification, not a generated public array binding.

The ownership gate uses all-zone malloc statistics. Ten thousand constructor/destroy cycles and ten thousand rejected second arguments leave no additional native blocks; a deliberate ten-thousand-String leak control is visible. The tagged controls separately replace some values with nil, pass the name's words as the value, omit the borrowed optional owner's release, and rotate array element copies. These are evaluated by mutationChildOutcome, which does not count crashes, skips, build failures or incomplete runs as semantic evidence.

Reproduce:

```sh
TMPDIR="$HOME/tmp" go test ./swiftgen -run '^(TestFoundationURLQueryItem|TestFoundationURLQueryItemConventions|TestFoundationURLQueryItemHashes|TestFoundationURLQueryItemParameterType|TestURLQueryItemInitializerAdmission|TestURLQueryItemSetterAdmission)$' -count=1 -v
TMPDIR="$HOME/tmp" go test -tags swiftgenmutation ./swiftgen -run '^TestFoundationURLQueryItemMutationTeeth$' -count=1 -v
```

The remaining public array routes need their own binding and emission: optional-array nil versus empty preservation, consuming setters versus borrowed method arguments, metadata-driven element copy and cleanup, closed or foreign element rejection, returned-element ownership, and declaration identity accounting. General nominal arrays remain refused. No C shim or static resilient element layout is introduced.
