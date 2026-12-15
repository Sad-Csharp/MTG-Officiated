"""Build compact data files for the MTG Rules app from official sources.

Inputs (raw/): cr.txt (Comprehensive Rules), oracle.jsonl.gz, rulings.jsonl.gz (Scryfall bulk).
Outputs (app/data/): rules.json, cards.json (search index), thumbs.json (search pictures), c/NN.json (card + rulings shards).
"""
import gzip, json, re, sys, hashlib, collections, pathlib

RAW = pathlib.Path(sys.argv[1])
OUT = pathlib.Path(sys.argv[2])
(OUT / "c").mkdir(parents=True, exist_ok=True)
SHARDS = 128

# ---------- Comprehensive Rules ----------
text = (RAW / "cr.txt").read_text(encoding="utf-8-sig").replace("\r\n", "\n").replace("\r", "\n")
lines = text.split("\n")
eff = re.search(r"These rules are effective as of ([A-Za-z]+ \d+, \d{4})", text).group(1)

# body starts at the second "1. Game Concepts"; glossary at the second "Glossary"; credits at second "Credits"
idx = [i for i, l in enumerate(lines) if l.strip() == "1. Game Concepts"]
body_start = idx[1]
g = [i for i, l in enumerate(lines) if l.strip() == "Glossary"]
gl_start = g[1]
c = [i for i, l in enumerate(lines) if l.strip() == "Credits"]
cr_end = c[1]

sections, rules = [], []
sec_re = re.compile(r"^(\d)\. (.+)$")
head_re = re.compile(r"^(\d{3})\. (.+)$")
rule_re = re.compile(r"^(\d{3}\.\d+[a-z]?)\.? (.+)$")
for l in lines[body_start:gl_start]:
    l = l.strip()
    if not l:
        continue
    m = sec_re.match(l)
    if m:
        sections.append({"n": m.group(1), "t": m.group(2)})
        continue
    m = head_re.match(l)
    if m:
        rules.append([m.group(1), m.group(2)])  # chapter heading, e.g. 702 Keyword Abilities
        continue
    m = rule_re.match(l)
    if m:
        rules.append([m.group(1), m.group(2)])
        continue
    # continuation (Example:, list lines) -> append to previous rule
    rules[-1].append(l)

glossary = []
cur = None
for l in lines[gl_start + 1:cr_end]:
    l = l.strip()
    if not l:
        cur = None
        continue
    if cur is None:
        cur = [l, []]
        glossary.append(cur)
    else:
        cur[1].append(l)
glossary = [[t, "\n".join(d)] for t, d in glossary if d]

# keyword lists from 701 (actions) and 702 (abilities): direct children like 702.2 Deathtouch
def children(ch):
    out = []
    for r in rules:
        m = re.fullmatch(ch + r"\.(\d+)", r[0])
        if m and int(m.group(1)) > 1:
            out.append([r[0], r[1].rstrip(".")])
    return out

kw_abilities = children("702")
kw_actions = children("701")
aw = next(r for r in rules if r[0] == "207.2c")[1]
aw_list = re.search(r"The ability words are (.+)\.$", aw).group(1)
ability_words = [w.strip() for w in re.split(r", (?:and )?|, and | and ", aw_list) if w.strip()]

(OUT / "rules.json").write_text(json.dumps({
    "effective": eff,
    "source": "https://magic.wizards.com/en/rules",
    "sections": sections,
    "rules": rules,
    "glossary": glossary,
    "kwAbilities": kw_abilities,
    "kwActions": kw_actions,
    "abilityWords": ability_words,
}, ensure_ascii=False, separators=(",", ":")), encoding="utf-8")
print("rules", len(rules), "glossary", len(glossary), "kwA", len(kw_abilities), "kwAct", len(kw_actions), "aw", len(ability_words), "eff", eff)

# ---------- Cards ----------
brackets = json.loads((OUT / "brackets.json").read_text(encoding="utf-8"))
gc_names = {n for cat in brackets["gameChangers"]["categories"] for n in cat["cards"]}
fast_names = set(next(c["cards"] for c in brackets["gameChangers"]["categories"] if c["id"] == "fast"))
# Corrections for announcements newer than Scryfall's data. Applied only to data older than the cutoff,
# so once Scryfall catches up its own legality is used again.
legal_over = brackets["legalityOverrides"] if sys.argv[3] < brackets.get("legalityOverridesBefore", "0000") else {}

SKIP = {"token", "double_faced_token", "emblem", "art_series", "vanguard"}
EXTRA = re.compile(r"extra turn", re.I)
MLD = re.compile(
    r"(destroy all (?:non\w+ )?lands|destroy all permanents|return all lands|exile all lands|"
    r"each (?:player|opponent) sacrifices (?:all|\w+ or more|half)[^.]*lands|lands don't untap|"
    r"nonbasic lands are mountains|(?:all )?lands are (?:no longer|\w+ in addition)|"
    r"artifacts and lands don't untap|players can't untap more than one)", re.I)

rul = collections.defaultdict(list)
with gzip.open(RAW / "rulings.jsonl.gz", "rt", encoding="utf-8") as f:
    for line in f:
        r = json.loads(line)
        rul[r["oracle_id"]].append([r["published_at"], r["source"], r["comment"]])

def shard_of(oid):
    return int(hashlib.md5(oid.encode()).hexdigest()[:4], 16) % SHARDS

index, shards, thumb = [], collections.defaultdict(dict), {}
seen = set()
with gzip.open(RAW / "oracle.jsonl.gz", "rt", encoding="utf-8") as f:
    for line in f:
        cd = json.loads(line)
        if cd.get("layout") in SKIP or "oracle_id" not in cd and not cd.get("card_faces"):
            continue
        oid = cd.get("oracle_id") or cd["card_faces"][0].get("oracle_id")
        if not oid or oid in seen:
            continue
        seen.add(oid)
        name = cd["name"]
        faces = cd.get("card_faces") if cd.get("card_faces") and "oracle_text" not in cd else None
        def face(x):
            o = {"n": x.get("name", ""), "m": x.get("mana_cost", ""), "t": x.get("type_line", ""), "o": x.get("oracle_text", "")}
            if x.get("power") is not None: o["p"] = f'{x["power"]}/{x["toughness"]}'
            if x.get("loyalty") is not None: o["l"] = x["loyalty"]
            if x.get("defense") is not None: o["d"] = x["defense"]
            return o
        fs = [face(x) for x in faces] if faces else [face(cd)]
        alltext = " ".join(x["o"] for x in fs)
        legal = cd.get("legalities", {}).get("commander", "not_legal")
        front = name.split(" // ")[0]
        if name in legal_over: legal = legal_over[name]
        elif front in legal_over: legal = legal_over[front]
        gc = name in gc_names or front in gc_names
        flags = 0
        if gc: flags |= 1
        if legal == "banned": flags |= 2
        if legal == "not_legal": flags |= 4
        if gc and (name in fast_names or front in fast_names): flags |= 8
        if EXTRA.search(alltext) and re.search(r"take|takes|gets", alltext, re.I): flags |= 16
        if MLD.search(alltext): flags |= 32
        sh = shard_of(oid)
        rec = {"id": oid, "n": name, "f": fs, "ci": "".join(cd.get("color_identity", [])), "lg": legal,
               "kw": cd.get("keywords", []), "u": cd.get("scryfall_uri", "").split("?")[0],
               "r": sorted(rul.get(oid, []), key=lambda x: x[0])}
        if gc: rec["gc"] = True
        def imkey(u):
            m = re.search(r"/normal/((?:front|back)/[0-9a-f]/[0-9a-f]/[0-9a-f-]+)\.jpg", u or "")
            return m.group(1) if m else None
        if cd.get("image_uris"):
            im = [imkey(cd["image_uris"].get("normal"))]
        else:
            im = [imkey((x.get("image_uris") or {}).get("normal")) for x in (cd.get("card_faces") or [])]
        im = [x for x in im if x]
        if im: rec["im"] = im
        thumb[name] = im[0].split("/")[-1].replace("-", "") if im else ""
        shards[sh][name] = rec
        index.append([name, sh, flags])

index.sort(key=lambda x: x[0].lower())
for sh, d in shards.items():
    (OUT / "c" / f"{sh:03d}.json").write_text(json.dumps(d, ensure_ascii=False, separators=(",", ":")), encoding="utf-8")
(OUT / "cards.json").write_text(json.dumps({"updated": sys.argv[3], "cards": index}, ensure_ascii=False, separators=(",", ":")), encoding="utf-8")
# Small search-result pictures: one Scryfall image id per index entry, same order, loaded after the index.
(OUT / "thumbs.json").write_text(json.dumps({"updated": sys.argv[3], "t": [thumb.get(i[0], "") for i in index]}, separators=(",", ":")), encoding="utf-8")

missing = sorted(n for n in gc_names if not any(i[0] == n or i[0].split(" // ")[0] == n for i in index))
print("cards", len(index), "shards", len(shards), "rulings for", sum(1 for i in index if shards[i[1]][i[0]]["r"]), "GC missing:", missing)
