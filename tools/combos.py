"""Extract Commander-legal two-card combos from Commander Spellbook's export into data/combos.json.

A two-card combo here is a Commander Spellbook variant that uses exactly two cards and needs nothing else on the
battlefield (no "requires" pieces), and that produces something infinite, a win, a lock or extra turns. These are what
the Commander brackets mean by two-card combos. Usage: python tools/combos.py <variants.json> <out.json>
"""
import json
import re
import sys

import ijson

STRONG = re.compile(r"infinite|win the game|lock|extra turn|lose the game|each opponent loses", re.I)


def main(src: str, out: str) -> None:
    combos, stamp = [], ""
    with open(src, "rb") as f:
        for prefix, event, value in ijson.parse(f):
            if prefix == "timestamp":
                stamp = value
                break
    with open(src, "rb") as f:
        for v in ijson.items(f, "variants.item", use_float=True):
            if v.get("status") != "OK" or v.get("requires"):
                continue
            uses = v.get("uses") or []
            if len(uses) != 2 or not (v.get("legalities") or {}).get("commander"):
                continue
            feats = [p["feature"]["name"] for p in v.get("produces") or []]
            if not any(STRONG.search(x) for x in feats):
                continue
            a, b = (u["card"]["name"] for u in uses)
            cmd = [u["card"]["name"] for u in uses if u.get("mustBeCommander")]
            # Most telling results first: wins, then infinites.
            feats.sort(key=lambda x: (0 if re.search(r"win|lose", x, re.I) else 1 if re.search(r"infinite", x, re.I) else 2, x))
            combos.append([a, b, ", ".join(feats[:3]), v["id"], v.get("bracketTag") or "", 1 if cmd else 0])
    combos.sort(key=lambda c: (c[0].lower(), c[1].lower()))
    with open(out, "w", encoding="utf-8") as f:
        json.dump({"updated": stamp[:10], "source": "https://commanderspellbook.com", "combos": combos}, f,
                  ensure_ascii=False, separators=(",", ":"))
    print(f"Two-card combos: {len(combos)} (Commander Spellbook export {stamp[:10]})")


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
