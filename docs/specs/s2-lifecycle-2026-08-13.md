# S2 lifetime and thread contract

## Contract

[PROVED] `Run` requires the process main thread and rejects recursive entry
while an outer `Run` callback owns the runtime. [PROVED: `swiftui.Run` and
`TestRunRejectsWrongThread`/`TestLifecycle`]

[PROVED] Views and hosts are owned by the `App` that created them. `Host`
rejects a view whose `App` pointer differs from its receiver, in addition to
the existing nil/closed checks. [PROVED: `swiftui.App.Host` and
`TestLifecycle`]

[PROVED] The existing lifecycle oracle covers view/host double-close,
closed-object rejection, post-`Run` App/View/Binding misuse, and the existing
closed-host mutation. The new oracle adds recursive `Run` and cross-App view
misuse without showing or activating a window. [PROVED:]

```text
go test -count=1 -tags swiftuioracle ./swiftui \
  -run '^TestLifecycle(Oracle|Mutation)$' -v
PASS
```

## Mutation evidence

[PROVED] Removing the recursive-`Run` guard on disk made the oracle RED:

```text
recursive Run was accepted
FAIL github.com/tmc/swiftgo/swiftui
```

[PROVED] Removing `v.app != a` from `App.Host` on disk made the oracle RED:

```text
Host accepted a View owned by another App
FAIL github.com/tmc/swiftgo/swiftui
```

Both source mutations were verified on disk before execution and restored from
persistent copies under `~/tmp/swiftgo-s2-mutations-20260813`. [PROVED]

[INFERRED] This closes the S2 cross-App and callback-reentry gaps on the
current host. It does not establish the multi-version S5 compatibility set or
replace the separate S3 execution-manifest and S4 counter gates.
