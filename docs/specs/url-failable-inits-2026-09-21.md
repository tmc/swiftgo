# The URL family's failable initializers are worth three rows, and they ship

2026-09-21, session FCF3C337, measured at HEAD `b6cdf22e` in
`~/tmp/wt-fi-FCF3C337`. Every number was produced on the day it was written.

The live first-blocker histogram ranks `failable-initializer` second in the URL
family, at 9 of 9 real API -- behind only the 12 rows that are type
declarations and so unreachable by construction. That ranking makes it look
like the largest actionable group. It is not.

## The measurement, per identity

`Generator.FailableInitializers` is an opt-in list of exact identities. Each of
the nine was opted in ALONE, so a row that binds is attributed to itself rather
than to the set, and the accepted identity set was diffed against baseline in
both directions:

| identity | binds | gained | lost |
| --- | --- | --- | --- |
| `ext:URL.init?(_: System.FilePath)` | no | 0 | 0 |
| `ext:URL.init?(_: System.FilePath, isDirectory:)` | no | 0 | 0 |
| `URL.init?(string:)` | **yes** | 1 (itself) | 0 |
| `URL.init?(string:relativeTo:)` | **yes** | 1 (itself) | 0 |
| `URL.init?(string:encodingInvalidCharacters:)` | **yes** | 1 (itself) | 0 |
| `URL.init?(dataRepresentation:relativeTo:isAbsolute:)` | no | 0 | 0 |
| `URL.init?(resolvingBookmarkData:options:relativeTo:bookmarkDataIsStale:)` | no | 0 | 0 |
| `ext:URL.init?(template:variables:)` | no | 0 | 0 |
| `ext:URL.init?(resource:)` | no | 0 | 0 |

Three bind, six do not. No row gained anything but itself, and no row lost
anything, so there is no cascade in either direction.

## What that means for the two URL numbers

The three that bind are exactly the three `Foundation.URL.init?` entries in
`example/localefacts/internal/foundation/swiftgen.json`'s `failableinits`. So
the opt-in is not leaving anything on the table: **opting in all nine gains the
same three rows the shipped package already has.**

CLAUDE.md records the default-policy/shipped gap as 96 vs 99 and says "the gap
is exactly the opt-in set". This measures the decomposition: the opt-in list
has five entries, and exactly three of them are URL-family rows, which is the
whole of the gap. 96 + 3 = 99.

**This does not take the decision about which number the project quotes.** That
is the user's. It removes one reason to take it: a reader who assumed the
default policy was hiding nine bindable rows can stop assuming that. It is
hiding three, and they are shipped.

## What the six actually need

Each is refused for its parameter list, not for being failable. The shapes,
which are six separate lowerings and not one:

- `System.FilePath`, twice -- a type from another module entirely.
- `Foundation.Data` with `Foundation.URL?` and a `Swift.Bool`.
- `Foundation.Data` with `URL.BookmarkResolutionOptions`, an option set.
- `URL.Template` with a `[URL.Template.VariableName : URL.Template.Value]`
  dictionary -- no dictionary parameter lowering is measured anywhere.
- `Foundation.URLResource`.

Sizing the group at 9 treats these as one lever. They are six, of differing
difficulty, and the histogram's own reason string says so: "admission is per
identity and each parameter list needs its own measured lowering."

## The falsifier

If any of the six is opted in and binds, this record is wrong about that row.
Re-run the per-identity probe rather than the set: a set run cannot attribute a
gain, and this group's whole point is that the rows do not share a blocker.
