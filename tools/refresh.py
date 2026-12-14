"""Download the latest official data and rebuild data/ for The Phylactory.

Sources: the Comprehensive Rules text from magic.wizards.com/en/rules, and Scryfall's
Oracle Cards and Rulings bulk files. Run: python tools/refresh.py
"""
import gzip, json, pathlib, re, subprocess, sys, urllib.parse, urllib.request

ROOT = pathlib.Path(__file__).resolve().parent.parent
RAW = ROOT / ".raw"
HEADERS = {"User-Agent": "ThePhylactory/0.3 (+https://github.com/Sad-Csharp/The-Phylactory)",
           "Accept": "application/json;q=0.9,*/*;q=0.8"}


def get(url: str) -> bytes:
    with urllib.request.urlopen(urllib.request.Request(url, headers=HEADERS), timeout=300) as r:
        return r.read()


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
