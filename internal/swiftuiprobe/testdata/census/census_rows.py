#!/usr/bin/env python3
"""Write the @_cdecl source census consumed by this directory's gates."""

import csv
import glob
import os
import sys


def functions(source):
    offset = 0
    marker = '@_cdecl("'
    while True:
        start = source.find(marker, offset)
        if start < 0:
            return
        start += len(marker)
        end_name = source.find('"', start)
        if end_name < 0:
            return
        name = source[start:end_name]
        open_brace = source.find("{", end_name)
        if open_brace < 0:
            return
        depth = 0
        nested = False
        for end in range(open_brace, len(source)):
            if source[end] == "{":
                depth += 1
                nested = nested or depth > 1
            elif source[end] == "}":
                depth -= 1
                if depth == 0:
                    yield name, nested
                    offset = end + 1
                    break
        else:
            raise ValueError("unmatched brace for " + name)


def main():
    if len(sys.argv) != 2:
        raise SystemExit("usage: census_rows.py sources-dir")
    writer = csv.writer(sys.stdout, lineterminator="\n")
    writer.writerow(["file", "cdecl_name", "has_nested_block"])
    pattern = os.path.join(sys.argv[1], "bridge_*.swift")
    for path in sorted(glob.glob(pattern)):
        with open(path, encoding="utf-8") as source_file:
            for name, nested in functions(source_file.read()):
                writer.writerow([os.path.basename(path), name, str(nested).lower()])


if __name__ == "__main__":
    main()
