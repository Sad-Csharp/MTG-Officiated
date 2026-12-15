"""Writes data/banned.json: every card banned in Commander, from the card shards build.py wrote.

Cards are grouped the way the official list reads: cards banned one by one, then the groups banned as a whole
(Conspiracy cards, ante cards, and the cards Wizards removed from every format in 2020 for racist imagery).
"""
import json, pathlib, sys

# Removed from all formats by Wizards on June 10, 2020 (racist or culturally offensive imagery).
OFFENSIVE = {"Invoke Prejudice", "Cleanse", "Stone-Throwing Devils", "Pradesh Gypsies", "Jihad", "Imprison", "Crusade"}
# Legal in a deck or as the commander, but can't be a companion (Commander panel, February 9, 2026).
BANNED_AS_COMPANION = ["Lutri, the Spellchaser"]


def group(rec: dict) -> str:
    types = " ".join(f["t"] for f in rec["f"])
    text = " ".join(f["o"] for f in rec["f"]).lower()
    if rec["n"] in OFFENSIVE:
        return "offensive"
    if "Conspiracy" in types:
        return "conspiracy"
    if "for ante" in text or " ante" in text:
        return "ante"
    return "card"


def main(data_dir: str, updated: str) -> None:
    data = pathlib.Path(data_dir)
    out = {"card": [], "conspiracy": [], "ante": [], "offensive": []}
    for shard in sorted((data / "c").glob("*.json")):
        for name, rec in json.loads(shard.read_text(encoding="utf-8")).items():
            if rec.get("lg") == "banned":
                out[group(rec)].append(name)
    for names in out.values():
        names.sort(key=str.lower)
    (data / "banned.json").write_text(json.dumps({"updated": updated, "groups": out, "companion": BANNED_AS_COMPANION},
                                                 ensure_ascii=False, separators=(",", ":")), encoding="utf-8")
    print("banned", {k: len(v) for k, v in out.items()})


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
