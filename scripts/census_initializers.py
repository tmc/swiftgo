#!/usr/bin/env python3
"""Enumerate the residual initializer refusal from sdkcensus -detail JSONL.

Usage: python3 scripts/census_initializers.py DETAIL.jsonl
The parameter axis checks spelling only; it does not prove receiverParams passes.
"""

import collections
import hashlib
import json
import re
import sys

def parameter_types(identity):
    body = identity.split('.init(', 1)[1].rsplit(')', 1)[0]
    if not body:
        return []
    parts = []
    start = depth = 0
    for i, char in enumerate(body):
        if char in '([<':
            depth += 1
        elif char in ')]>':
            depth -= 1
        elif char == ',' and depth == 0:
            parts.append(body[start:i].strip())
            start = i + 1
    parts.append(body[start:].strip())
    return [p.split(': ', 1)[-1] for p in parts]


path = sys.argv[1]
data = open(path, 'rb').read()
rows = [json.loads(line) for line in data.splitlines()]
reason = 'initializer is ambiguous or unsupported'
key = lambda r: (r['framework'], r.get('parent_type', ''))
inits = collections.defaultdict(list)
for r in rows:
    if r['kind'] == 'init':
        inits[key(r)].append(r)
selected = [r for r in rows if r.get('reason') == reason]
if not selected:
    raise SystemExit('VACUOUS: no selected initializer rows')
parents = {key(r) for r in selected}
admitted = {'Int', 'Int64', 'String', 'Bool', 'Double', 'Float', 'Int?'}
admitted |= {'Swift.' + s for s in admitted}
admitted |= {'CGFloat', 'CoreFoundation.CGFloat', 'TimeInterval', 'Foundation.TimeInterval'}
buckets = collections.Counter()
axis = collections.Counter()
cross = collections.Counter()
outside = collections.Counter()
malformed = []
for r in selected:
    siblings = inits[key(r)]
    assert siblings
    accepted = any(not s.get('reason') for s in siblings)
    bucket = 'P3' if accepted else 'P0' if len(siblings) == 1 else 'P1' if all(s.get('reason') == reason for s in siblings) else 'P2'
    buckets[bucket] += 1
    params = parameter_types(r['identity'])
    bad = [p for p in params if p not in admitted]
    if any(re.match(r'^\w+:', p) or p.endswith(':') for p in params):
        malformed.append(r['identity'])
    label = 'outside' if bad else 'admissible'
    axis[label] += 1
    cross[bucket, label] += 1
    outside.update(set(bad))
    assert accepted == bool(r.get('receiver_bound'))
noninit = [r for r in rows if key(r) in parents and r['kind'] != 'init']
noaccepted = {p for p in parents if not any(not r.get('reason') for r in inits[p])}
print('sha256', hashlib.sha256(data).hexdigest())
print('rows', len(rows), 'selected', len(selected), 'parents', len(parents), 'joined init rows', sum(len(inits[p]) for p in parents))
print('frozen', sum(bool(r.get('parent_frozen')) for r in selected), 'generic', sum(bool(r.get('parent_generic')) for r in selected), 'of', len(selected))
print('buckets', sorted(buckets.items()))
print('parameter axis', sorted(axis.items()))
print('cross', sorted(cross.items()))
print('malformed', len(malformed), collections.Counter(malformed))
print('outside families', outside.most_common(7))
print('noninit refused', sum(bool(r.get('reason')) for r in noninit), 'accepted', sum(not r.get('reason') for r in noninit), 'joined', len(noninit))
print('refused noninit kinds', collections.Counter(r['kind'] for r in noninit if r.get('reason')))
print('parents without accepted init', len(noaccepted), 'refused noninit', sum(bool(r.get('reason')) and key(r) in noaccepted for r in noninit))
