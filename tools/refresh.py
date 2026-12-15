"""Download the latest official data and rebuild data/ for MTG Officiated.

Sources: the Comprehensive Rules text from magic.wizards.com/en/rules, Scryfall's
Oracle Cards and Rulings bulk files, Commander Spellbook's combo export, and Scryfall's
Secret Lair and set lists. Run: python tools/refresh.py
"""
import gzip, json, pathlib, re, subprocess, sys, urllib.parse, urllib.request

ROOT = pathlib.Path(__file__).resolve().parent.parent
RAW = ROOT / ".raw"
HEADERS = {"User-Agent": "MTGOfficiated/0.8 (+https://github.com/Sad-Csharp/The-Phylactory)",
           "Accept": "application/json;q=0.9,*/*;q=0.8"}


def get(url: str) -> bytes:
    with urllib.request.urlopen(urllib.request.Request(url, headers=HEADERS), timeout=300) as r:
        return r.read()


def download_to(url: str, dest: pathlib.Path) -> None:
    with urllib.request.urlopen(urllib.request.Request(url, headers=HEADERS), timeout=600) as r, open(dest, "wb") as f:
        while chunk := r.read(1 << 20):
            f.write(chunk)


def main() -> None:
    RAW.mkdir(exist_ok=True)

    page = get("https://magic.wizards.com/en/rules").decode("utf-8", "replace")
    links = sorted(set(re.findall(r"https://media\.wizards\.com/[^\"'<>]+?\.txt", page)))
    if not links:
        sys.exit("Could not find the Comprehensive Rules .txt link on magic.wizards.com/en/rules")
    cr_url = urllib.parse.quote(links[-1], safe=":/")
    (RAW / "cr.txt").write_bytes(get(cr_url))
    print("Rules:", links[-1])

    bulk = {b["type"]: b for b in json.loads(get("https://api.scryfall.com/bulk-data"))["data"]}
    for kind, name in (("oracle_cards", "oracle.jsonl.gz"), ("rulings", "rulings.jsonl.gz")):
        b = bulk[kind]
        url = b.get("jsonl_download_uri") or b["download_uri"]
        (RAW / name).write_bytes(get(url))
        print(f"{kind}: {b['updated_at']}")
    updated = bulk["oracle_cards"]["updated_at"][:10]

    subprocess.run([sys.executable, str(ROOT / "tools" / "build.py"), str(RAW), str(ROOT / "data"), updated], check=True)
    subprocess.run([sys.executable, str(ROOT / "tools" / "banned.py"), str(ROOT / "data"), updated], check=True)

    # Two-card combos for the deck check, from Commander Spellbook's daily export.
    try:
        download_to("https://json.commanderspellbook.com/variants.json", RAW / "variants.json")
        subprocess.run([sys.executable, str(ROOT / "tools" / "combos.py"), str(RAW / "variants.json"), str(ROOT / "data" / "combos.json")], check=True)
    except Exception as e:  # keep last week's combo list rather than failing the whole refresh
        print(f"::warning::Could not refresh two-card combos from Commander Spellbook: {e}")

    # Secret Lair drops and new sets for the Search tab (the app also loads these live).
    try:
        subprocess.run([sys.executable, str(ROOT / "tools" / "upcoming.py"), str(ROOT / "data" / "upcoming.json")], check=True)
    except Exception as e:
        print(f"::warning::Could not refresh Secret Lair drops and sets from Scryfall: {e}")

    # Warn when Scryfall's Game Changer flags no longer match data/brackets.json (the official list there is hand-kept).
    ours = {n for c in json.loads((ROOT / "data" / "brackets.json").read_text())["gameChangers"]["categories"] for n in c["cards"]}
    theirs = set()
    with gzip.open(RAW / "oracle.jsonl.gz", "rt", encoding="utf-8") as f:
        for line in f:
            c = json.loads(line)
            if c.get("game_changer"):
                theirs.add(c["name"].split(" // ")[0])
    if ours != theirs:
        print(f"::warning::Game Changer list differs from Scryfall. Only in brackets.json: {sorted(ours - theirs)}. "
              f"Only on Scryfall: {sorted(theirs - ours)}. Check Wizards' announcements and update data/brackets.json.")


if __name__ == "__main__":
    main()
