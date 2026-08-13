# Documentation map

Start with these documents:

| Document | Role |
| --- | --- |
| [`specs/spec.md`](specs/spec.md) | Enduring ABI rules, evidence discipline, and package architecture. |
| [`specs/completion.md`](specs/completion.md) | Current status, definitions of done, and ordered work. This is the governing roadmap. |
| [`ffi-memory-debugging.md`](ffi-memory-debugging.md) | Ownership and lifetime debugging rules. |

The other files have narrower roles:

- `specs/*-YYYY-MM-DD.md` are measurement reports or historical decisions.
  Their observations remain evidence at the recorded commit and host; their
  status sections are not current project state.
- `NEXT.md` and `NEXT-*.md` are historical handoffs. Follow links from the
  governing roadmap instead of treating their “next” sections as current.
- `swiftui-*` documents record the SwiftUI experiments and API work. The
  SwiftUI release status is summarized separately in the governing roadmap.

When two documents disagree about shipped behavior, the current code and its
tests win. Update `specs/completion.md` rather than appending another competing
roadmap.
