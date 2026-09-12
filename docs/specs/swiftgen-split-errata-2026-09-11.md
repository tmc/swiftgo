# swiftgen.go split citation errata — 2026-09-11

## Correction

`swiftgen/swiftgen.go` was 7,765 lines, 39% of the package, and held every
phase of generation in one file. It is now split by phase into eleven files.
The split moved declarations whole and changed no source line: the 200
top-level declarations are preserved exactly, and the four generated files of
`example/localefacts/internal/foundation` regenerate byte-identical across it.

The file that keeps the name is now 968 lines, so every citation naming a line
past 968 stopped resolving. The records below retained those citations. Their
original text is unchanged; this record carries the mapping.

## Where the old line bands went

Line numbers are positions in `swiftgen/swiftgen.go` as it stood at `7f48914`,
the commit before the split.

| Old line band | Current file |
| --- | --- |
| 3-971 | `swiftgen/swiftgen.go` |
| 973-1627 | swiftgen/generate.go |
| 1629-2285 | swiftgen/refuse.go |
| 2287-2886 | swiftgen/bind.go |
| 2888-4110 | swiftgen/bind_receiver.go |
| 4112-4527 | swiftgen/bind_member.go |
| 4529-4691 | swiftgen/plan.go |
| 4693-5347 | swiftgen/emit.go |
| 5349-6249 | swiftgen/emit_receiver.go |
| 6251-7066 | swiftgen/emit_verify.go |
| 7068-7765 | swiftgen/sample.go |

## Affected records and sites

Fifteen records, 49 distinct citations. The declaration named in the last
column is the one that encloses the cited line, which is a more durable
address than the line itself.

| Record | Stale citation | Now in |
| --- | --- | --- |
| a2-actors-and-main-actor-2026-08-25.md | `swiftgen/swiftgen.go@e65816bbe33e:1153` | swiftgen/generate.go (Generate) |
| b4b-resilient-inout-2026-08-19.md | `swiftgen/swiftgen.go@e65816bbe33e:1346` | swiftgen/generate.go (Generate) |
| b4c-nontrivial-inout-2026-08-19.md | `swiftgen/swiftgen.go@e65816bbe33e:1371-1386,1620-1655` | swiftgen/generate.go (Generate); swiftgen/generate.go (sortedAccepted); swiftgen/refuse.go (receiverRefusalWithConformance) |
| completion-2026-08-14.md | `swiftgen/swiftgen.go@e65816bbe33e:958-1042` | swiftgen/generate.go (Generate); `swiftgen/swiftgen.go` (RequirementsFor) |
| coreaidelegates-runtime-gate-2026-08-20.md | `swiftgen/swiftgen.go@e65816bbe33e:3114-3127` | swiftgen/bind_receiver.go (addReceiverMember) |
| coreaidelegates-runtime-gate-2026-08-20.md | `swiftgen/swiftgen.go@e65816bbe33e:3673-3681` | swiftgen/bind_receiver.go (receiverParamTypes) |
| deinitializer-tractability-correction-2026-09-07.md | `swiftgen/swiftgen.go@e65816bbe33e:1764-1767` | swiftgen/refuse.go (classReceiverSoleRefusal) |
| effort-model-2026-08-20.md | `swiftgen/swiftgen.go@e65816bbe33e:1205-1207` | swiftgen/generate.go (Generate) |
| final-tractability-mechanisms-2026-09-07.md | `swiftgen/swiftgen.go@e65816bbe33e:2053-2060,2081-2085` | swiftgen/refuse.go (receiverRefusalKind) |
| generic-interop-roadmap-2026-08-14.md | `swiftgen/swiftgen.go@e65816bbe33e:2624-2625` | swiftgen/bind.go (bindFunction) |
| generic-interop-roadmap-2026-08-14.md | `swiftgen/swiftgen.go@e65816bbe33e:2419-2449` | swiftgen/bind.go (bindFunction) |
| generic-interop-roadmap-2026-08-14.md | `swiftgen/swiftgen.go@e65816bbe33e:620-634,1542-1551` | swiftgen/generate.go (packageUsesFloat); `swiftgen/swiftgen.go` (InitializerBinding) |
| generic-interop-roadmap-2026-08-14.md | `swiftgen/swiftgen.go@e65816bbe33e:3066-3082` | swiftgen/bind_receiver.go (addReceiverMember); swiftgen/bind_receiver.go (receiverBindings) |
| owned-value-property-getters-2026-09-02.md | `swiftgen/swiftgen.go@e65816bbe33e:4426` | swiftgen/bind_member.go (propertyBindingRefusal) |
| owned-value-property-getters-2026-09-02.md | `swiftgen/swiftgen.go@e65816bbe33e:5252` | swiftgen/emit.go (emitPlan) |
| plan-013-drift-reconciliation-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:2110-2130` | swiftgen/refuse.go (receiverDeclAccepted) |
| plan-013-drift-reconciliation-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:2102-2122` | swiftgen/refuse.go (receiverDeclAccepted) |
| plan-013-drift-reconciliation-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:2523,2533` | swiftgen/bind.go (bindFunction) |
| plan-013-drift-reconciliation-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:2515,2525` | swiftgen/bind.go (bindFunction) |
| plan-013-drift-reconciliation-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:2876` | swiftgen/bind.go (receiverBound) |
| plan-013-drift-reconciliation-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:2868` | swiftgen/bind.go (?) |
| plan-013-drift-reconciliation-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:2984,2996` | swiftgen/bind_receiver.go (receiverBindings) |
| plan-013-drift-reconciliation-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:2976,2988` | swiftgen/bind_receiver.go (receiverBindings) |
| plan-013-drift-reconciliation-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:2972` | swiftgen/bind_receiver.go (receiverBindings) |
| plan-013-drift-reconciliation-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:2964` | swiftgen/bind_receiver.go (receiverBindings) |
| plan-013-drift-reconciliation-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:3003` | swiftgen/bind_receiver.go (receiverBindings) |
| plan-013-drift-reconciliation-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:2995` | swiftgen/bind_receiver.go (receiverBindings) |
| plan-013-drift-reconciliation-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:2864` | swiftgen/bind.go (nominalKind) |
| receiver-property-type-sole-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:1515-1521` | swiftgen/generate.go (packageUsesFloatTest); swiftgen/generate.go (packageUsesThrows) |
| residual-initializer-execution-2026-09-07.md | `swiftgen/swiftgen.go@e65816bbe33e:3142` | swiftgen/bind_receiver.go (receiverNominalName) |
| residual-initializer-execution-2026-09-07.md | `swiftgen/swiftgen.go@e65816bbe33e:3458-3510` | swiftgen/bind_receiver.go (buildReceiverBinding) |
| swiftui-first-blockers-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:1740-1742` | swiftgen/refuse.go (classReceiverSoleRefusal) |
| swiftui-first-blockers-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:1515-1521` | swiftgen/generate.go (packageUsesFloatTest); swiftgen/generate.go (packageUsesThrows) |
| swiftui-first-blockers-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:1563-1568` | swiftgen/generate.go (optionalPayloadKind); swiftgen/generate.go (packageUsesFloat) |
| swiftui-first-blockers-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:1572-1580` | swiftgen/generate.go (optionalPayloadKind); swiftgen/generate.go (packageUsesVector) |
| swiftui-first-blockers-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:1749-1752` | swiftgen/refuse.go (classReceiverSoleRefusal) |
| swiftui-first-blockers-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:1521-1545` | swiftgen/generate.go (packageUsesFloat); swiftgen/generate.go (packageUsesFloatTest) |
| swiftui-first-blockers-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:3091-3158` | swiftgen/bind_receiver.go (addReceiverMember); swiftgen/bind_receiver.go (receiverMethodGoNames) |
| swiftui-first-blockers-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:1576-1577` | swiftgen/generate.go (packageUsesVector) |
| swiftui-first-blockers-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:2375-2378` | swiftgen/bind.go (bindFunction) |
| swiftui-first-blockers-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:1588-1589` | swiftgen/generate.go (packageUsesVector) |
| swiftui-first-blockers-2026-08-22.md | `swiftgen/swiftgen.go@e65816bbe33e:2643-2678` | swiftgen/bind.go (bindFunction) |
| yield-chain-2026-08-21.md | `swiftgen/swiftgen.go@e65816bbe33e:1466` | swiftgen/generate.go (packageUsesGenericValues) |
| yield-chain-2026-08-21.md | `swiftgen/swiftgen.go@e65816bbe33e:1482` | swiftgen/generate.go (packageUsesAsyncIndirect) |
| yield-chain-2026-08-21.md | `swiftgen/swiftgen.go@e65816bbe33e:2097` | swiftgen/refuse.go (receiverHasProperty) |
| yield-chain-2026-08-21.md | `swiftgen/swiftgen.go@e65816bbe33e:1526` | swiftgen/generate.go (packageUsesFloatTest) |

## Line-range status

The mapping above says where each cited line band lives now. It does NOT
promise that the band still says what the citing record claimed, and for at
least some of these it demonstrably did not, well before the split:

- `swiftui-first-blockers-2026-08-22.md:104` cites
  `swiftgen/swiftgen.go@e65816bbe33e:1740-1742` for a gate on "top-level kind is not a
  function". At `7f48914` those three lines read `base.skipSoleMetrics = true`
  and its two neighbours.
- `yield-chain-2026-08-21.md:177` cites `swiftgen/swiftgen.go@e65816bbe33e:1466` for
  `Swift.Int`. At `7f48914` that line is a bare `}`.

These citations were dated at their record's revision and the file moved under
them across the intervening year of commits. They passed `speclint` only
because the file stayed long enough to contain the number. The split did not
break them; it made an existing breakage visible, which is the argument for
preferring a symbol over a line position in a file still under change.

Read every line band in the table above as a dated claim at its record's
original revision, not as a current-tree address.

## Disposition

The 49 citations are exempted by name through `speclint -errata`, not by
raising a ratchet budget. An exemption that stops suppressing anything is
reported as `stale-exemption`, so this list cannot quietly outlive the records
it covers.

The exemption keys on the path, not on the span: `speclint` strips the line
numbers before consulting the errata, so naming any one span of a file pardons
every span of it. The scope of this record is therefore the whole of
`swiftgen/swiftgen.go`, whose historical line positions are all equally
suspect after the split. The eleven files the split produced are deliberately
named here WITHOUT backticks, so that they are not citations and keep their
line ranges graded.
