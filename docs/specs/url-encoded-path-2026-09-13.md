# URL percent-encoded path

URL.path(percentEncoded:) now binds as PathPercentEncoded alongside the Path
property. It shares the exact URL Bool-argument admission policy of the five
optional component methods, but returns an owned String rather than String?.
The result plan retains both String words and the existing receiver reader
copies and releases the result.

TestURLPercentEncodedMethods now includes all six component methods, with
escaped Unicode paths and an explicit requirement that the inverted-encoding
control produce a path-method disagreement. The native differential and both
semantic controls pass. Constructor nil cases remain part of the fixture.

```sh
TMPDIR="$HOME/tmp" go test ./swiftgen -run '^TestURLPercentEncoded' -count=1 -v
```

The full Foundation census gains exactly the path method: 694 accepted and
6042 refused. The three-type URL family is 193/285; this is declaration
admission, separate from the named runtime qualification above.
