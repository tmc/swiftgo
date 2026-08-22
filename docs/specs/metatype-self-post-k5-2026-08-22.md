Metatype-self current-tree remeasurement at 9da3690

Result

The sole set remains exactly eight: Foundation 6, SwiftUI 2, CryptoKit 0.
They are the same eight identities recorded before Plan 013 and after Plan 013.
No metatype-self admission is licensed.

The visible baseline population did change after K5's parser correction:

| module | prior population | current population | proven non-generic struct/enum | mangleable static symbol | sole gains |
| --- | ---: | ---: | ---: | ---: | ---: |
| CryptoKit | 1 | 4 | 3 | 0 | 0 |
| Foundation | 84 | 121 | 114 | 45 | 6 |
| SwiftUI | 183 | 187 | 169 | 84 | 2 |
| total | 268 | 312 | 286 | 129 | 8 |

This is not evidence that the broad getter lift occurred. K5 corrected nested
nominal scope and admitted two named value chains; it did not lift the broad
getter-kind gate. The dependency claim remains deferred pending that actual
lift. The useful new finding is narrower: 44 more rows now reach the visible
metatype-self family, but none joins its sole set.

Method

The measurement ran in detached worktree
`~/tmp/swiftgo-metatype-current.9da3690`. It first ran the unmodified full
Generator for CryptoKit, Foundation and SwiftUI. Only indices whose actual
baseline refusal was the verbatim string
`metatype-self: static method; self is type metadata, which is not obtained`
entered the counterfactual population.

For each row, the counterfactual admitted only a synchronous static method of
a proven non-generic struct or enum. It checked the declaration's own generic
parameters, unread generic context, enclosing genericity, extension genericity,
and the parsed declaration of an extension target; it explicitly excluded
protocol/class and unknown-genericity rows. Each candidate then used the
ordinary synchronous parameter/result lowering, but its call was remangled as
the real static member (including the trailing `Z`) and probed in the real
framework image. Accepted index sets were diffed across the complete run.

Conservation controls held:

- CryptoKit: 4 population = 1 excluded + 3 static-symbol preflight failures.
- Foundation: 121 = 7 excluded + 69 preflight failures + 39 downstream
  refusals + 6 sole gains.
- SwiftUI: 187 = 18 excluded + 85 preflight failures + 82 downstream
  refusals + 2 sole gains.
- No accepted index was lost; no common accepted binding changed symbols; no
  unrelated index was gained.

Instrument controls

- Positive export controls resolved in all three real images:
  CryptoKit SymmetricKey.bitCount, Foundation URL.init(fileURLWithPath:), and
  SwiftUI HorizontalAlignment.center.
- A fabricated Swift symbol failed in all three images.
- The population and candidate set were non-empty.
- The result was neither all-pass nor all-fail: 8 of 129 mangleable candidates
  gained.
- Generic/protocol/class/unread rows were retained as negative controls.

The exact eight identities and symbols are in the committed JSON artifact:
`metatype-self-post-k5-2026-08-22.json`. The full scratch report, including
the separate not-a-function population diagnostic, remains at
`~/tmp/swiftgo-metatype-current-9da3690-2026-08-22.json`.

Artifact SHA-256:
`dac70a6433bf9fd02d771120bf99abb08943ae6cca142487f50078e31c4f7f21`

Command:

```
METATYPE_REPORT=~/tmp/swiftgo-metatype-current-9da3690-2026-08-22.json \
  go test -count=1 -timeout 90m ./swiftgen \
  -run '^TestCurrentMetatypeSole$' -v
```

Decision

Keep metatype-self deferred. Eight sole gains do not license a synchronous
static-method slice, and K5 did not perform the broad getter lift that was the
preregistered trigger for reconsidering it.
