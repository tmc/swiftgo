#!/usr/bin/env python3
"""Replay the retained initializer trace and enumerate exact-name consumers.

Only reads retained JSONL. No SDK walks, runtime probes, or third-party modules.
"""

import argparse
import collections
import hashlib
import json
import pathlib
import re


def require(condition, message):
    if not condition:
        raise ValueError(message)


def read(path):
    return [json.loads(line) for line in path.read_text().splitlines()]


def key(row):
    return row['framework'], row['index'], row['identity']


def formal_text(row):
    """Decode parameter regions from swiftgen.go:3458-3510 declIdentity."""
    identity = row['identity']
    if row['kind'] == 'func':
        # Each parameter is :label=type#inout; results follow the final marker.
        return ' '.join(re.findall(r':[^:=#]*=(.*?)#(?:true|false)(?=:|->|$)', identity))
    if row['kind'] not in ('init', 'subscript'):
        return ''
    marker = '.' + row['kind'] + '('
    start = identity.find(marker)
    require(start >= 0, 'missing formal marker: ' + identity)
    start += len(marker)
    depth = 1
    for end in range(start, len(identity)):
        if identity[end] == '(':
            depth += 1
        elif identity[end] == ')':
            depth -= 1
        if depth == 0:
            return identity[start:end]
    raise ValueError('unclosed formal region: ' + identity)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--detail', type=pathlib.Path, required=True)
    parser.add_argument('--paths', type=pathlib.Path, required=True)
    parser.add_argument('--trace', type=pathlib.Path, required=True)
    parser.add_argument('--out', type=pathlib.Path, required=True)
    parser.add_argument('--mutation', choices=['drop-path', 'disable-matcher'])
    args = parser.parse_args()
    rows, paths, events = read(args.detail), read(args.paths), read(args.trace)
    if args.mutation == 'drop-path':
        paths = paths[1:]
    selected = {key(r): r for r in rows
                if r.get('reason') == 'initializer is ambiguous or unsupported'}
    require(len(rows) == 50694 and len({key(r) for r in rows}) == 50694,
            'raw population or duplicate identity')
    require(len(selected) == 1084, 'selected population')
    require(len(paths) == 1084 and {key(p) for p in paths} == set(selected),
            'selected path coverage')
    terminals = collections.defaultdict(list)
    visits = collections.defaultdict(list)
    admitted = collections.defaultdict(list)
    for number, event in enumerate(events, 1):
        for declaration in event['declarations'] or []:
            identity = (event['framework'], declaration['index'], declaration['identity'])
            if identity not in selected:
                continue
            if event['terminal']:
                terminals[identity].append((number, event['branch']))
            if event['branch'] == 'initializer.visited':
                visits[identity].append(number)
            if event['branch'] == 'initializer.parameters.admitted':
                admitted[identity].append(number)
    for path in paths:
        identity = key(path)
        require(terminals[identity] == [(path['event_id'], path['branch'])],
                'terminal mismatch: ' + str(identity))
        require(path['parent'] == selected[identity].get('parent_type', ''),
                'parent mismatch: ' + str(identity))
        require(bool(admitted[identity]) == path['parameters_admitted'],
                'admission mismatch: ' + str(identity))
        if admitted[identity]:
            require(len(visits[identity]) == len(admitted[identity]) == 1 and
                    visits[identity][0] < admitted[identity][0] < path['event_id'],
                    'admission ordering: ' + str(identity))
    no_members = [p for p in paths if p['branch'] == 'parent.no_members.failed']
    parents = {(p['framework'], p['parent']) for p in no_members}
    require(len(no_members) == 241 and len(parents) == 226, 'no-members population')
    accepted = [r for r in rows if not r.get('reason')]
    require(len(accepted) == 2870, 'accepted population')

    def mentions(full, text):
        if args.mutation == 'disable-matcher':
            return False
        return bool(re.search(r'(?<![\w.])' + re.escape(full) + r'(?![\w.])', text))

    nominal = 'CreateMLComponents.JointKey'
    controls = [
        ('func', 'Other.T.use:key=' + nominal + '#false->Swift.Int', True),
        ('func', 'Other.T.use:callback=(Swift.Int) -> ' + nominal + '#false->Swift.Int', True),
        ('func', 'Other.T.make:x=Swift.Int#false->' + nominal, False),
        ('func', nominal + '.factory->Swift.Int', False),
        ('func', 'Other.T.use:key=' + nominal + '.Child#false', False),
        ('init', 'Other.T.init(key: ' + nominal + ')', True),
        ('subscript', 'Other.T.subscript(key: ' + nominal + ')->Swift.Int.getter', True),
        ('subscript', 'Other.T.subscript(key: Swift.Int)->' + nominal + '.getter', False),
        ('subscript', 'Other.T.subscript(f: (Swift.Int) -> Swift.Int)->' + nominal + '.getter', False),
    ]
    for kind, identity, wanted in controls:
        require(mentions(nominal, formal_text({'kind': kind, 'identity': identity})) == wanted,
                'consumer matching calibration: ' + identity)
    inventory = []
    for path in no_members:
        framework, parent = path['framework'], path['parent']
        full = framework + '.' + parent
        # Search formal argument text, excluding the callee name and result type.
        consumers = [r for r in accepted if mentions(full, formal_text(r))]
        same = [r for r in accepted if r['framework'] == framework and
                r.get('parent_type') == parent]
        receivers = [r for r in same if r.get('receiver_bound') and r['kind'] != 'init']
        siblings = [r for r in rows if r['framework'] == framework and
                    r.get('parent_type') == parent and r['kind'] != 'init']
        inventory.append({
            'initializer': {k: path[k] for k in ('framework', 'index', 'identity', 'parent', 'event_id')},
            'accepted_formal_mentions': consumers,
            'accepted_receiver_members': receivers,
            'same_parent_accepted_rows': same,
            'non_initializer_rows': siblings,
            'result': 'NOT-FOUND on exact-name accepted surface' if not consumers and not receivers else 'inspect',
        })
    summary = {
        'raw_rows': len(rows), 'selected_rows': len(selected), 'selected_paths': len(paths),
        'branches': dict(collections.Counter(v[0][1] for v in terminals.values())),
        'visited': sum(bool(v) for v in visits.values()),
        'admitted': sum(bool(v) for v in admitted.values()),
        'inspected_initializers': len(no_members), 'inspected_parents': len(parents),
        'accepted_rows_scanned_per_initializer': len(accepted),
        'formal_match_initializers': sum(bool(i['accepted_formal_mentions']) for i in inventory),
        'receiver_match_initializers': sum(bool(i['accepted_receiver_members']) for i in inventory),
        'same_parent_accepted_initializers': sum(bool(i['same_parent_accepted_rows']) for i in inventory),
        'same_parent_accepted_unique_rows': len({key(r) for i in inventory for r in i['same_parent_accepted_rows']}),
        'input_sha256': {name: hashlib.sha256(getattr(args, name).read_bytes()).hexdigest()
                         for name in ('detail', 'paths', 'trace')},
    }
    args.out.mkdir(parents=True, exist_ok=True)
    (args.out / 'population.jsonl').write_text(''.join(json.dumps(i, sort_keys=True) + '\n' for i in inventory))
    (args.out / 'summary.json').write_text(json.dumps(summary, indent=2) + '\n')
    print(json.dumps(summary, indent=2))


if __name__ == '__main__':
    main()
