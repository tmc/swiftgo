#!/usr/bin/env python3
"""Verify the bounded obsoleted/type populations from retained artifacts.

Usage: python3 scripts/verify-final-tractability.py BASELINE TARGET14 CHARTS PARSED
PARSED is the JSON output of swiftinterface.ParseModuleFile(CHARTS, "Charts").
This script does not scan an SDK, invoke Classify, or run Swift/runtime probes.
"""
import collections
import hashlib
import json
import pathlib
import sys

BASE_HASH = "70e6cc4112e4553afe81735b22b9674b49f6d0fa0a903b0eb57e78242dcbc15c"
TARGET_HASH = "95bef62e1ede363b68d23b7c82cb7a9cf664320d0dda18507ef508b812979a0d"
CHARTS_HASH = "0027436a686153f55fda56753cc7c8965011a0948db5b183afc4d82a16e1633b"
TYPE_REASON = "not a function; only functions are bound"
OBSOLETE_REASON = "unavailable: obsoleted in macOS 15.0; the target is macOS 26.0"
EMIT_REASON = "emit-into-client: body is emitted into the client; no ABI symbol exists to call"


def require(ok, message):
    if not ok:
        raise ValueError(message)


def pinned(path, want):
    data = pathlib.Path(path).read_bytes()
    require(hashlib.sha256(data).hexdigest() == want, "hash mismatch: " + str(path))
    return data


def key(row):
    return row["framework"], row["index"]


def function_identity(decl):
    # The six selected declarations are ordinary type-scoped functions.
    require(decl["Scope"] == "type" and decl["Kind"] == "func", "Charts function scope/kind")
    result = decl["Module"] + "." + decl["ParentType"] + "." + decl["Name"]
    for param in decl["Params"]:
        result += ":" + param["Label"] + "=" + param["Type"] + "#" + str(param["InOut"]).lower()
    for value in decl["Results"]:
        result += "->" + value
    return result


def verify(rows, later, charts):
    refused = [r for r in rows if r.get("reason")]
    kept = [r for r in refused if "extension target is foreign module" not in r["reason"]]
    population = [len(rows), len(refused), len({r["reason"] for r in refused}),
                  len(refused) - len(kept), len(kept), len({r["reason"] for r in kept})]
    require(population == [50694, 47824, 3626, 1696, 46128, 3439], "baseline population")
    require(len({key(r) for r in rows}) == 50694, "duplicate baseline keys")
    other = {key(r): r for r in later}
    require(len(later) == len(other) == 50694, "target14 population/keys")
    types = [r for r in kept if TYPE_REASON in r["reason"]]
    kinds = collections.Counter(r["kind"] for r in types)
    require(len(types) == 3777 and kinds == {"struct": 2892, "enum": 510, "class": 375}, "type population/kinds")
    obsolete = [r for r in kept if "unavailable: obsoleted in macOS " in r["reason"]]
    require(len(obsolete) == 6, "obsoleted population")
    require({key(r) for r in obsolete} == {("Charts", i) for i in [140, 141, 188, 189, 479, 480]}, "obsoleted keys")
    for row in types + obsolete:
        dest = other.get(key(row))
        require(dest is not None, "missing target14 join")
        require((dest["identity"], dest["kind"]) == (row["identity"], row["kind"]), "target14 identity/kind mismatch")
        require(dest.get("reason") == (TYPE_REASON if row in types else EMIT_REASON), "target14 reason mismatch")
    require(len(charts) == 988, "Charts parser population")
    source_rows = []
    for row in obsolete:
        require(row["reason"] == OBSOLETE_REASON, "obsoleted baseline reason")
        decl = charts[row["index"]]
        require(function_identity(decl) == row["identity"], "Charts source identity mismatch")
        attrs = decl["Attributes"]
        require("@_alwaysEmitIntoClient" in attrs, "Charts missing affirmative AEIC attribute")
        require(not any(a.startswith("@backDeployed") for a in attrs), "Charts back-deployed attribute")
        require(decl["IsPublic"] and decl["IsStatic"], "Charts public/static facts")
        require(any(a["Platform"] == "macOS" and a["Obsoleted"] == "15.0" for a in decl["Availability"]), "Charts obsoleted attribute")
        source_rows.append({"index": row["index"], "identity": row["identity"], "attributes": attrs})
    return {"population": population, "type_rows": len(types), "type_kinds": kinds,
            "type_target14_joined": len(types), "obsoleted_rows": len(obsolete),
            "obsoleted_target14_joined": len(obsolete), "Charts_parser_rows": len(charts),
            "Charts_source_joined": len(source_rows), "Charts_source_rows": source_rows,
            "scope": "callable declaration rows under stated fleet constraints; no runtime measurement"}


def main():
    require(len(sys.argv) == 5, __doc__)
    rows = [json.loads(s) for s in pinned(sys.argv[1], BASE_HASH).splitlines()]
    later = [json.loads(s) for s in pinned(sys.argv[2], TARGET_HASH).splitlines()]
    pinned(sys.argv[3], CHARTS_HASH)
    charts = json.loads(pathlib.Path(sys.argv[4]).read_bytes())
    print(json.dumps(verify(rows, later, charts), indent=2))


if __name__ == "__main__":
    try:
        main()
    except (ValueError, KeyError, IndexError) as error:
        sys.exit(str(error))
