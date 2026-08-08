#!/usr/bin/env python3
"""Bucket the SwiftUI bridge's nested @_cdecl wrappers by the SwiftUI
mechanism each one needs, so the reachability denominator is measured
rather than assumed.

    static      -> TupleView (fixed arity)        proved by T1
    conditional -> _ConditionalContent<A,B>       T7
    dynamic     -> ForEach / collection conformances  T8

Usage: swiftui-nested-buckets.py <Sources-dir>
"""
import collections, glob, os, re, sys

CDECL = re.compile(r'@_cdecl\("([^"]+)"\)')
DYNAMIC = re.compile(r'ForEach|\.map\b|\bfor\b')
CONDITIONAL = re.compile(r'\bif\b|\belse\b|\bswitch\b')


def wrapper_bodies(path):
    lines = open(path).read().split('\n')
    for i, line in enumerate(lines):
        m = CDECL.search(line)
        if not m:
            continue
        depth, started, body = 0, False, []
        for nxt in lines[i + 1:i + 80]:
            depth += nxt.count('{') - nxt.count('}')
            body.append(nxt)
            if '{' in nxt:
                started = True
            if started and depth <= 0:
                break
        yield m.group(1), '\n'.join(body)


def main(root):
    counts, names, total = collections.Counter(), collections.defaultdict(list), 0
    for path in sorted(glob.glob(os.path.join(root, '*.gen.swift'))):
        for name, body in wrapper_bodies(path):
            total += 1
            # A nested lexical block means the wrapper builds a view tree
            # inline rather than forwarding a single call.
            if not (re.search(r'\{[^}]*\n', body) and body.count('{') > 1):
                continue
            kind = ('dynamic' if DYNAMIC.search(body)
                    else 'conditional' if CONDITIONAL.search(body)
                    else 'static')
            counts[kind] += 1
            names[kind].append(name)

    nested = sum(counts.values())
    print(f'total @_cdecl wrappers : {total}')
    print(f'nested (build a tree)  : {nested}')
    print(f'flat  (single forward) : {total - nested}\n')
    for kind, mech in (('static', 'TupleView — proved (T1)'),
                       ('conditional', '_ConditionalContent<A,B> — T7'),
                       ('dynamic', 'ForEach / collections — T8')):
        print(f'  {kind:12} {counts[kind]:4}   {mech}')
    print(f'\nreachable = 96 flat exported + {counts["static"]} static '
          f'= {96 + counts["static"]} of {total} '
          f'({(96 + counts["static"]) / total * 100:.1f}%)')
    for kind in ('conditional', 'dynamic'):
        print(f'\n{kind} examples: ' + ', '.join(names[kind][:8]))


if __name__ == '__main__':
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    main(sys.argv[1])
