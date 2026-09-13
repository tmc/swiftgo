# URL percent-encoded methods

The generator admits exactly URL.host(percentEncoded:), user(percentEncoded:),
password(percentEncoded:), query(percentEncoded:) and fragment(percentEncoded:).
Each takes Bool and returns String?. Native Swift SIL gives
`(Bool, @in_guaranteed URL) -> @owned Optional<String>`: the argument is in x0,
self in x20, and the two result words in x0/x1. The existing String? getter
reader copies the bytes into Go and releases the owned Swift result.

Where a property already occupies the plain Go name, the method uses its
argument label: QueryPercentEncoded, for example, coexists with Query.
Admission excludes other modules, receiver types, extensions, signatures,
throwing/async/mutating/static methods and frozen or generic parents.

The native differential covers escaped user/password/host, Unicode query,
empty and absent components, a heap-backed query and a decoded NUL fragment.
A malformed URL also exercises a nil failable constructor. Method verification
now unwraps that constructor on both Go and Swift paths. Reversing the Bool
argument and dropping present optional results independently produce semantic
comparison failures; compilation failures do not count as mutation evidence.

Reproduce:

```sh
TMPDIR="$HOME/tmp" go test ./swiftgen -run '^TestURLPercentEncoded' -count=1 -v
```

The default Foundation census gains exactly five declaration rows and loses
none: 673 accepted and 6063 refused out of 6736. These five are independently
executed by the native test; this count does not qualify unrelated declarations.
