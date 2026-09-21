// Sdkcensus walks every Swift interface in the macOS SDK and reports what
// swiftgo can bind.
//
// It has three modes.
//
// By default it prints the whole-SDK rollup: how many declarations were
// accepted, how many refused, and the refusal reasons ranked by size. The
// ranking is first-blocker only. A declaration is reported under the first
// clause that turned it down, and lifting that clause has repeatedly exposed
// a second one standing behind it, so a group's size is the size of an
// investigation and not of a fix.
//
// The -family flag reports one type family instead, using the same predicate
// the committed gate uses, and suppresses the rollup: those numbers are the
// denominator the family was cut out of, not an answer to what was asked.
// -examples lists real-API identities under each refusal reason, because a
// reason is a sentence about a shape and the shape is usually only legible
// from the rows it refused.
//
// The -progress flag answers how far along the project is, which neither of
// the others can. Accepted means the generator emitted a binding. It does not
// mean the binding was ever run against Swift, so -progress prints the
// accepted count only beside the hand-adjudicated proven count in
// proven.json, which is the repository's only verification number.
//
// The -detail stream carries one row per declaration, with its refusal
// reason, its family and why no caller would call it, so a consumer can
// reproduce any of the above rather than re-deriving it with a filter of its
// own.
//
// Usage:
//
//	sdkcensus [-only framework] [-family name [-examples n]] [-progress]
//	          [-detail file.jsonl] [-out summary.json] [-target triple]
package main
