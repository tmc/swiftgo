# S0 lifetime discriminator

This report records the S0 experiment from `completion-2026-08-13.md` at
`8b3c2b5`. The existing tagged failures are not sufficient evidence for an S1
production lifetime redesign: they run `NSApplication.run` around the test
pump, while the shipped consumer runs `swiftui.Run` around `NSApplication.run`.

The independent review from iTerm session `56B8` is preserved at
`~/tmp/agent-collab/swiftgo/20260813-56B8ED50-s0-s1-lifetime-discriminator.md`.
It required a standalone production consumer with four isolated arms:

1. no close control;
2. close an unhosted view during the active loop;
3. close a visible host during the active loop;
4. stop the loop and let `Run` clean up.

Each arm retained the same AppKit callback target and required these markers in
order: callback entered, close result, second run-loop turn, loop stopped, and
`Run returned`. A child that stopped before the final marker was rejected by
the parent. That rejection was observed before the final marker was added.

The resulting consumer harness is
`example/swiftuicounter/lifetime_darwin_arm64_test.go`. It uses production
nesting (`swiftui.Run` -> `NSApplication.run`) and no oracle-only deferral.

## Results

| Arm | Runs | Result |
| --- | ---: | --- |
| control | 20 | 20/20 final markers, exit 0 |
| view close | 20 | 20/20 final markers, exit 0 |
| host close | 20 | 20/20 final markers, exit 0 |
| cleanup | 20 | 20/20 final markers, exit 0 |

Command:

    go test -count=1 -tags swiftuioracle ./example/swiftuicounter -run '^TestProductionLifetimeOracle$' -v

Observed result: PASS, 37.587s.

The production close-during-pump hazard was not reproduced. The current
`swiftui` tagged crash therefore remains a harness-nesting failure candidate,
not an evidenced production lifetime defect. Do not land S1 from this result.
The next valid step is to repair or instrument the tagged harness boundary, or
obtain object-level evidence identifying a destroyed value later referenced by
AppKit. The existing post-`PASS` crash and visible-host map-count mismatch do
not provide that evidence.

## Harness shutdown probe

An uncommitted variant moved `os.Exit` out of the pump callback, sent
`NSApplication stop:` from that callback, and intended to exit after
`NSApplication.run` returned. The focused lifecycle and host children still
failed, now at the attempted `stop:` message, while the visible-host
registration assertion remained false. That variant was restored and was not
committed. It is evidence that the tagged harness shutdown boundary needs a
more precise AppKit experiment; it is not evidence for changing production
`Close`.

## Resolution

The tagged harness was repaired without changing the production API: its main
thread now services the test-function channel directly instead of wrapping
nested `Run` calls in an outer `NSApplication.run`. The temporary
oracle-only `deferHostClose` and `deferViewClose` policy was removed, so
production and oracle builds now use the same eager close behavior.

Focused lifecycle, host, and visible-host oracles passed, followed by the full
tagged package gate:

    go test -count=1 -tags swiftuioracle ./swiftui/

Observed result: PASS, 151.438s. Restoring the outer AppKit pump reproduces the
post-`PASS` crash; retaining the old deferred host policy reproduces the
visible-host registration failure. Those mutations are the RED evidence for
the harness and policy changes.
