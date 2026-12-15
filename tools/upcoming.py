"""Build data/upcoming.json: Secret Lair drops and new or upcoming sets, from Scryfall.

The app fetches the same data live from Scryfall when it can; this file is the
offline fallback. Drop names and notes come from tools/secretlair.json.
Run: python tools/upcoming.py data/upcoming.json
"""
import datetime, json, pathlib, sys, time, urllib.parse, urllib.request

ROOT = pathlib.Path(__file__).resolve().parent.parent
HEADERS = {"User-Agent": "MTGOfficiated/0.8 (+https://github.com/Sad-Csharp/The-Phylactory)", "Accept": "application/json"}
MAIN_SETS = {"expansion", "core", "masters", "commander", "draft_innovation", "funny", "starter"}


def get(url: str) -> dict:
    with urllib.request.urlopen(urllib.request.Request(url, headers=HEADERS), timeout=60) as r:
        return json.load(r)


def slim(c: dict) -> dict:
    face = (c.get("card_faces") or [c])[0]
    imgs = c.get("image_uris") or face.get("image_uris") or {}
    return {"id": c["id"], "n": c["name"], "fn": c.get("flavor_name", ""), "d": c["released_at"], "s": c["set"],
            "m": face.get("mana_cost", ""), "t": face.get("type_line", c.get("type_line", "")),
            "o": face.get("oracle_text", ""), "a": c.get("artist", ""),
            "img": imgs.get("small", ""), "lg": imgs.get("normal", ""), "u": c.get("scryfall_uri", "").split("?")[0]}


def search(q: str) -> list:
    url = "https://api.scryfall.com/cards/search?" + urllib.parse.urlencode({"q": q, "order": "released", "dir": "asc", "unique": "prints"})
    out = []
    while url:
        try:
            page = get(url)
        except urllib.error.HTTPError as e:
            if e.code == 404:  # Scryfall answers 404 when nothing matches
                return out
            raise
        out += page["data"]
        url = page.get("next_page") if page.get("has_more") else None
        time.sleep(0.6)  # Scryfall asks for at most 2 search requests a second
    return out


def main(dest: str) -> None:
    today = datetime.date.today()
    since = (today - datetime.timedelta(days=21)).isoformat()
    cards = [slim(c) for c in search(f"e:sld date>={since}")]
    sets = []
    for s in get("https://api.scryfall.com/sets")["data"]:
        if s["set_type"] in MAIN_SETS and not s.get("digital") and not s.get("parent_set_code") and s.get("released_at", "") >= (today - datetime.timedelta(days=60)).isoformat():
            sets.append({"code": s["code"], "n": s["name"], "d": s["released_at"], "k": s["card_count"], "icon": s.get("icon_svg_uri", "")})
    sets.sort(key=lambda s: s["d"])
    curated = json.loads((ROOT / "tools" / "secretlair.json").read_text(encoding="utf-8"))["drops"]
    out = {"updated": today.isoformat(), "slCards": cards, "slDrops": curated, "sets": sets}
    pathlib.Path(dest).write_text(json.dumps(out, ensure_ascii=False, separators=(",", ":")), encoding="utf-8")
    print(f"Upcoming: {len(cards)} Secret Lair cards, {len(curated)} named drops, {len(sets)} sets")


if __name__ == "__main__":
    main(sys.argv[1] if len(sys.argv) > 1 else str(ROOT / "data" / "upcoming.json"))
