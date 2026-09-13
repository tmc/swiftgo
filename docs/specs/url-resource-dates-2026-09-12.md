# URLResourceValues optional Date setters

This slice binds creationDate, contentAccessDate and contentModificationDate as getter/setter pairs. Each getter returns an owned `*Date`, or nil for no date. Each setter copies its `*Date` input; nil clears the property. The input remains the caller's, and every returned Date must be closed independently.

`swiftgen/urlresourcedates.go` admits only these three Foundation.URLResourceValues properties with the exact Foundation.Date? result and get/set accessors. The existing metadata/VWT optional owned-result path supplies each getter. Other date properties, other optional payloads, generic or frozen parents, classes, static members, extensions, coroutine accessors and unsupported verdicts remain refused by this setter admission. Date? is not lowered through a presumed spare bit or static Date layout.

`swiftgen/urlresourcedates_darwin_test.go` compiles independent Swift callers. Each getter returns Optional<Date> indirectly from an indirectly borrowed receiver. Each setter consumes an indirect Optional<Date> argument and mutates indirect URLResourceValues self. Its argument is in x0 and self in x20. The generated setter checks the receiver, input handle/generation and Date metadata identity before copying. Some is constructed with Runtime.NewOptionalSome; none with Runtime.NewOptionalNone. Successful calls consume the temporary optional, after which its Go buffer is discarded without destroying the consumed Swift value. Rejected calls destroy the initialized optional instead. The caller's Date is never transferred.

The native oracle compares 21 combinations: three properties with nil, zero, negative fractional, positive fractional, large, and submillisecond timestamps. It compares timestamp bit patterns rather than formatted calendar strings. Every property is overwritten repeatedly, source Dates are closed after setting, and retained getter results remain correct after subsequent overwrites and receiver closure. Six closed/foreign/metadata/nil-receiver guards per property protect the boundary. Nil Date itself is valid and clears the field. The generated differential also executes its ordinary Date observations and default nil optional results.

A separate filesystem test sets contentModificationDate through URL.setResourceValues, closes the original Date, and compares os.Stat's stored modification timestamp with a separately compiled Swift program applying the same value. Creation and access dates are qualified as resource-value fields; this test does not make filesystem-specific claims about setting them.

The ownership gate warms and measures 3,000 resource-value create/set/get/destroy cycles. Each cycle sets all three dates. It separately makes 3,000 rejected some and none calls to each setter. All-zone malloc statistics report the native allocation balance, with a deliberate 3,000-resource-owner leak required to be visible. The installed Date payload is measured trivial; an omitted Date payload destructor would not be observable as a native reference leak. The calibrated release control therefore drops URLResourceValues dictionary destruction while discarding its Go buffer safely. It is a lifecycle-test mutation, not a claim that the Date destructor itself owns references.

Tagged controls redirect the creation setter to the access setter, replace some with none, consume the caller's Date instead of copying it, and omit resource-owner destruction. They must complete and fail semantically; a null control must pass. The caller-ownership check observes consumed input storage before any native getter could dereference it. Crashes, skipped tests, incomplete runs and build failures do not count. Seventeen declaration mutations and an unprobeable setter case protect the admission boundary.

Reproduce:

```sh
TMPDIR="$HOME/tmp" go test ./swiftgen -run '^TestFoundationURLResourceDates' -count=1 -v
TMPDIR="$HOME/tmp" go test -tags swiftgenmutation ./swiftgen -run '^TestFoundationURLResourceDatesMutationTeeth$' -count=1 -v
```

The three new declaration identities are Foundation.URLResourceValues.creationDate.getter,setter, Foundation.URLResourceValues.contentAccessDate.getter,setter and Foundation.URLResourceValues.contentModificationDate.getter,setter. No generic optional-Date setter route or C shim is introduced.
