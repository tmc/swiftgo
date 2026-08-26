Independent S0/S1 verdict at HEAD 8b3c2b5: do not block production on the current three tagged failures yet.

Evidence I reran:

- Pump-only control: `go test -count=20 -tags swiftuioracle ./swiftui/ -run '^TestGeneratedSupported$'` passed 20/20. The recurring `TestMain` pump is not independently unstable in this short control.
- Focused lifecycle set: `TestLifecycleOracle` and `TestHostOracle` each print their semantic success marker and `PASS`, then SIGSEGV while `NSApplication.run` is still executing at `swiftui_darwin_arm64_test.go:116`. This happens with `deferHostClose` and `deferViewClose` true, so it does not demonstrate production eager `Close`.
- `TestVisibleHostOracle` is not lifetime evidence: deferred `Host.Close` deliberately leaves `h` in `a.hosts` until `closeNative`, while the test asserts immediate removal (`host_darwin_arm64.go:409-429` versus test lines 1127-1140).
- The external counter smoke, which imports the production package without `_test.go` initialization, passes. It never enters the long-lived `NSApplication.run` path, so it does not settle Close-during-pump.

Exact next experiment:

Build a standalone external consumer, not a `swiftui` package test, using production nesting:

    swiftui.Run -> NSApplication.run

Drive one retained main-run-loop callback and four isolated child-process arms with identical setup:

1. no-close control;
2. close an unhosted `View` while the loop is active;
3. close a visible `Host` while the loop is active;
4. stop the loop without explicit close and let `Run` clean up.

Each arm must emit durable phase markers: callback entered, `Close` returned, a second run-loop turn executed, loop stopped, and `Run` returned. Credit success only on the final marker plus exit 0. Run each arm 20 times. Keep the callback target retained and identical across arms. Do not use the `swiftuioracle` tag or private defer flags.

Discriminator:

- If arm 2 or 3 crashes while arm 1 is 20/20 green, and removing `Close` makes that same arm green, that is a production-topology lifetime hazard and blocks release.
- If all four arms are 20/20 green while the existing `NSApplication.run -> pump callback -> swiftui.Run` topology still crashes, classify the present reproduction as harness-nesting-only. That does not prove universal safety, but it means S1 cannot be justified by these failures.
- If arm 1 crashes, STOP: the driver is invalid.
- If no arm reproduces in 20 runs, STOP with “production hazard not reproduced”; do not land a lifetime redesign from inference.

Before S1 blocks, require either the controlled production reproduction above or object-level evidence identifying a destroyed Host/View later referenced by AppKit, plus an eager-close RED / proposed-policy GREEN mutation. A post-`PASS` crash at `TestMain.run`, an early success marker, or `TestVisibleHost`'s map-count mismatch is insufficient.
