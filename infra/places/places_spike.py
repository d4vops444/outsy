"""Spike #55: coverage and quality of the Overture places theme inside the Braga box. Measurement only.

Offline (run with --network none). Two modes.
Analyse: --data DIR --out DIR. Input: <data>/place.parquet (official CLI, GeoParquet, bbox filter) and its .state file
(the release id the CLI recorded); optional <data>/{land,land_use,infrastructure,water}.parquet for the nature
complement. Output in <out>, all generated here so the anonymisation is mechanical:
  REPORT.md        public: aggregate numbers only, each source shown as a letter (A = most records)
  report.local.md  local (git-ignored): the same numbers with the dataset names and licences, the biggest
                   source categories that fell into "other", and 20 sample names per category
  secrets.local    local: the provider/dataset words, one per line, for the check mode
Check:   --check-names secrets.local --root DIR. Fails (exit 1, never printing a word) if any of those words appears in
any file of DIR that is not a *.local* file: the guard for README, comments, tests and script, not only REPORT.md.
Nothing is printed except counts: no names, websites, phones or addresses reach the logs. Phones, websites and
addresses are only used as present/absent flags and are never stored in any output (the raw download still holds them:
delete data/places/out when done). Records of private lodging are left out unless --include-private-lodging.
Pure logic (mapping, duplicates, confidence, anonymiser) is at the top and is covered by test_places_spike.py.
"""
import argparse
import json
import math
import os
import random
import re
import sys
import unicodedata
from collections import Counter, defaultdict

BOX = (-8.79, 41.28, -8.07, 41.80)
CONF_STEPS = (0.5, 0.7, 0.9)
DUP_METRES = 25.0
COS_LAT = math.cos(math.radians(41.54))  # box centre; error over 25 m is far below the threshold
M_PER_DEG = 111_320.0
SAMPLES = 20
ORDER = ("eat", "cafe", "nature", "culture", "stay", "do", "other")
PT = {"eat": "Comer", "cafe": "Café", "nature": "Natureza", "culture": "Cultura", "stay": "Ficar", "do": "Fazer", "other": "outros"}

# Records whose taxonomy path holds one of these labels (exact match, anywhere in the hierarchy or as the primary label)
# are rented homes of private people: personal data (name, phone, address are theirs). Left out unless asked for.
PRIVATE_LODGING = ("holiday_rental_home", "private_lodging")

RELEASE_RE = re.compile(r"\d{4}-\d{2}-\d{2}\.\d+")  # e.g. 2026-11-18.0; checked with fullmatch
LABEL_RE = re.compile(r"[a-z0-9_]+")  # taxonomy labels; checked with fullmatch

# Source taxonomy label -> UI category. Plain dict, easy to review. A record's hierarchy (broad to specific) is walked
# from the most specific label to the broadest; the first label found here wins. Anything not found is "other".
# Judgement calls: bakery -> cafe (a Portuguese "pastelaria"); bars, pubs, cocktail bars and lounges -> cafe;
# winery and brewery -> do; gym and spa -> do. Tapas bars and gastropubs stay with the restaurants (eat).
CATEGORY_MAP = {
    # eat: the whole food-and-drink branch by default ...
    "food_and_drink": "eat",
    "candy_store": "other", "delicatessen": "other",
    # ... except what is a cafe (coffee, tea, pastry) or a bar (alcoholic_beverage_venue holds bar > pub, cocktail_bar,
    # wine_bar, ..., beer_garden and lounge)
    "cafe": "cafe", "coffee_shop": "cafe", "tea_room": "cafe", "bubble_tea_shop": "cafe", "smoothie_juice_bar": "cafe",
    "bakery": "cafe", "bagel_shop": "cafe", "dessert_shop": "cafe",
    "alcoholic_beverage_venue": "cafe", "bar": "cafe",
    # ... and what is something to do
    "winery": "do", "brewery": "do",
    # nature
    "geographic_entities": "nature",  # beach, mountain, lake, river, waterfall, forest, nature_reserve, hot_springs, canal
    "built_feature": "other",  # bridge, quay (inside geographic_entities)
    "marina": "do",
    "park": "nature", "dog_park": "nature", "national_park": "nature",
    "playground": "other", "water_park": "do",
    "recreational_trail_or_path": "nature", "hiking_trail": "nature",
    # culture
    "historic_site": "culture", "memorial_site": "culture", "cultural_center": "culture", "place_of_worship": "culture",
    "museum": "culture", "art_gallery": "culture", "street_art": "culture", "performing_arts_venue": "culture",
    "theatre_venue": "culture", "music_venue": "culture", "auditorium": "culture", "movie_theater": "culture",
    "science_attraction": "culture", "library": "culture",
    # stay: every lodging (hotel, hostel, holiday rental, campground, ...)
    "lodging": "stay",
    # do
    "amusement_attraction": "do", "animal_attraction": "do", "nightlife_venue": "do", "festival_venue": "do",
    "gaming_venue": "do", "recreational_equipment_rental": "do", "tour_operator": "do", "visitor_center": "do",
    "adventure_sport": "do", "adventure_sports_center": "do", "atv_recreation_park": "do", "bowling_alley": "do",
    "diving_center": "do", "golf_course": "do", "horse_riding": "do", "horseback_riding_service": "do",
    "kiteboarding": "do", "laser_tag": "do", "miniature_golf_course": "do", "paintball": "do", "race_track": "do",
    "shooting_range": "do", "skate_park": "do", "skating_rink": "do", "surfing_school": "do", "swimming_pool": "do",
    "water_sport": "do", "indoor_playcenter": "do",
    "gym": "do", "spa": "do",
}

# Portuguese nature words (no accents), looked for as whole words in the names of ALL records, to see how much
# nature the source labels hide in other categories (a viewpoint filed as a historic site, say).
NATURE_WORDS = ("miradouro", "praia", "trilho", "percurso", "ecopista", "cascata", "serra", "albufeira", "barragem",
                "lagoa", "rio", "mata", "parque", "jardim")

# Nature complement: classes of other Overture themes that can fill what the places theme lacks. Counts only.
BASE_NATURE = {
    "land": ("peak", "hill", "cliff", "beach", "cave_entrance", "valley", "saddle", "mountain_range", "wetland", "dune"),
    "land_use": ("park", "village_green"),
    "infrastructure": ("viewpoint", "camp_site"),
    "water": ("river", "lake", "waterfall", "spring", "reservoir"),
}


# ---------- pure logic ----------
def category_of(hierarchy):
    for label in reversed(hierarchy or []):
        if label in CATEGORY_MAP:
            return CATEGORY_MAP[label]
    return "other"


def conf_flags(c):
    """(>=0.5, >=0.7, >=0.9); a missing confidence is False for all (counted apart as 'none')."""
    return tuple(c is not None and c >= t for t in CONF_STEPS)


def norm_name(s):
    """Lower case, no accents, letters and digits only (so 'Pingo-Doce' == 'pingo doce' == 'PINGO DOCE')."""
    s = unicodedata.normalize("NFKD", s or "").casefold()
    s = "".join(ch for ch in s if not unicodedata.combining(ch))
    return re.sub(r"[\W_]+", "", s)


def duplicate_roots(names, lons, lats, max_m=DUP_METRES, max_near=1000):
    """Union-find over records with the same non-trivial normalised name closer than max_m.
    Returns (one root per record, number of grid cells whose neighbourhood was cut at max_near records).
    Within a name group the records are bucketed in max_m x max_m cells and each record is only compared with the 3x3
    cells around it, so a chain with thousands of branches is not O(k^2).
    shortcut: a neighbourhood above max_near records is cut (duplicates may be missed there; the count is reported)."""
    parent = list(range(len(names)))

    def find(i):
        while parent[i] != i:
            parent[i] = parent[parent[i]]
            i = parent[i]
        return i

    groups = defaultdict(list)
    for i, nm in enumerate(names):
        if len(nm) >= 2:
            groups[nm].append(i)
    def xy(i):
        return lons[i] * COS_LAT * M_PER_DEG, lats[i] * M_PER_DEG

    capped = 0
    for idx in groups.values():
        if len(idx) < 2:
            continue
        cells = defaultdict(list)
        for i in idx:
            x, y = xy(i)
            cells[(math.floor(x / max_m), math.floor(y / max_m))].append(i)
        for (cx, cy), members in cells.items():
            near = [j for dx in (-1, 0, 1) for dy in (-1, 0, 1) for j in cells.get((cx + dx, cy + dy), ())]
            if len(near) > max_near:
                capped += 1
                near = near[:max_near]
            for i in members:
                xi, yi = xy(i)
                for j in near:
                    if j > i:
                        xj, yj = xy(j)
                        if math.hypot(xi - xj, yi - yj) < max_m:
                            parent[find(i)] = find(j)
    return [find(i) for i in range(len(names))], capped


def private_lodging_label(hierarchy, primary):
    """The private-lodging label found on the taxonomy path (most specific first), or None."""
    for lab in [primary] + list(reversed(hierarchy or [])):
        if lab in PRIVATE_LODGING:
            return lab
    return None


def check_release(release):
    """The release id goes into a versioned file and the logs: only YYYY-MM-DD.N is accepted (value never printed)."""
    if not isinstance(release, str) or not RELEASE_RE.fullmatch(release):
        raise SystemExit("refused: the release id has an unexpected format")
    return release


def check_labels(hierarchy, primary):
    """Source labels go into Markdown tables: only [a-z0-9_]+ is accepted (value never printed)."""
    for lab in list(hierarchy or []) + ([primary] if primary else []):
        if not isinstance(lab, str) or not LABEL_RE.fullmatch(lab):
            raise SystemExit("refused: a source label has an unexpected format")


def md_text(s):
    """Text from the data for a Markdown line: no control characters, no newlines, no | ` [ ] < > \\ (so no table breaks,
    links, images or HTML); whitespace collapsed."""
    s = "".join(" " if unicodedata.category(ch)[0] == "C" else ch for ch in str(s or ""))
    return re.sub(r"\s+", " ", re.sub(r"[|`\[\]<>\\]", " ", s)).strip()


def find_leaky_files(root, words):
    """Names (not words) of the files under root that contain any word, whole-word and case-insensitive. Files with
    '.local' in the name are the local ones and are skipped. Fails closed: an unreadable file counts as leaky."""
    pats = [re.compile(r"(?<![A-Za-z0-9])" + re.escape(w) + r"(?![A-Za-z0-9])", re.I) for w in words if len(w) >= 2]
    bad, seen = [], 0
    for dirpath, _, files in os.walk(root):
        for fn in sorted(files):
            if ".local" in fn:
                continue
            seen += 1
            path = os.path.join(dirpath, fn)
            try:
                with open(path, encoding="utf-8") as f:
                    text = f.read()
            except (OSError, UnicodeDecodeError):
                bad.append(path)
                continue
            if any(p.search(text) for p in pats):
                bad.append(path)
    return bad, seen


def name_words(s):
    """Set of normalised whole words of a name (lower case, no accents), to find nature words in any category."""
    s = unicodedata.normalize("NFKD", s or "").casefold()
    s = "".join(ch for ch in s if not unicodedata.combining(ch))
    return set(re.findall(r"[^\W_]+", s))


def letter(i):
    s = ""
    i += 1
    while i:
        i, r = divmod(i - 1, 26)
        s = chr(65 + r) + s
    return s


def assign_letters(counts):
    """dataset -> 'A', 'B', ... by descending record count (ties by name, so the output is deterministic)."""
    return {d: letter(k) for k, (d, _) in enumerate(sorted(counts.items(), key=lambda kv: (-kv[1], kv[0])))}


def leaks(text, secrets):
    """Secrets (provider/dataset words) found in the text as whole words, case-insensitive."""
    return sorted(s for s in secrets if len(s) >= 2 and re.search(r"(?<!\w)" + re.escape(s) + r"(?!\w)", text, re.I))


def summarise(recs):
    s = Counter(n=len(recs))
    for r in recs:
        for k in ("addr", "web", "phone"):
            s[k] += r[k]
        f = conf_flags(r["conf"])
        s["conf_none"] += r["conf"] is None
        perm = r["status"] == "permanently_closed"
        s["perm"] += perm
        s["temp"] += r["status"] == "temporarily_closed"
        s["perm_c70"] += perm and f[1]  # closed but still confident: the docs say 0, the data may differ
        for t, ok in zip(CONF_STEPS, f, strict=True):
            s[f"c{int(t * 100)}"] += ok
            s[f"net{int(t * 100)}"] += ok and not perm
        s["dup"] += r["dup"]
        s["dup_extra"] += r["dup_extra"]
    return s


def pct(a, b):
    return f"{100 * a / b:.1f}%" if b else "n/a"


def cell(a, b):
    return f"{a} ({pct(a, b)})"


# ---------- reading ----------
def load_places(path, include_private=False):
    """Returns (records, provider words, info). info: excluded private-lodging counts by would-be category and by label,
    and the number of duplicate-detection cells that were cut."""
    import pyarrow.parquet as pq
    import shapely

    t = pq.read_table(path, columns=["geometry", "confidence", "websites", "phones", "addresses", "names", "sources",
                                     "operating_status", "taxonomy"])
    g = shapely.from_wkb(t["geometry"].to_numpy(zero_copy_only=False))
    xs, ys = shapely.get_x(g).tolist(), shapely.get_y(g).tolist()
    col = {k: t[k].to_pylist() for k in t.schema.names if k != "geometry"}
    recs, secrets, keep = [], set(), []
    info = {"excluded": Counter(), "excluded_labels": Counter(), "capped": 0, "include_private": include_private}
    for i in range(t.num_rows):
        tax = col["taxonomy"][i] or {}
        hier = tax.get("hierarchy") or []
        check_labels(hier, tax.get("primary"))
        addr = col["addresses"][i] or []
        ds, lic = set(), {}
        for e in col["sources"][i] or []:
            if e["record_id"] is None:  # the aggregator's own confidence calculation, not a data provider
                continue
            ds.add(e["dataset"])
            lic.setdefault(e["dataset"], set()).add(e["license"] or "unknown")
            secrets.update(v for v in (e["dataset"], e["provider"], e["resource"]) if v)
        cat = category_of(hier)
        private = private_lodging_label(hier, tax.get("primary"))
        if private and not include_private:
            info["excluded"][cat] += 1
            info["excluded_labels"][private] += 1
            continue
        name = (col["names"][i] or {}).get("primary") or ""
        keep.append(i)
        recs.append({
            "cat": cat, "label": tax.get("primary") or "(no category)", "hier": hier,
            "conf": col["confidence"][i], "status": col["operating_status"][i],
            "addr": bool(addr and addr[0].get("freeform")), "web": bool(col["websites"][i]), "phone": bool(col["phones"][i]),
            "ds": frozenset(ds), "lic": lic, "name": name, "words": name_words(name), "lon": xs[i], "lat": ys[i],
        })
    roots, info["capped"] = duplicate_roots([norm_name(r["name"]) for r in recs], [xs[i] for i in keep], [ys[i] for i in keep])
    size, seen = Counter(roots), set()
    for r, root in zip(recs, roots, strict=True):
        r["dup"] = size[root] > 1
        r["dup_extra"] = root in seen
        seen.add(root)
    return recs, secrets, info


def load_base(data):
    out = {}
    try:
        import pyarrow.parquet as pq
    except ImportError:
        return out
    for theme, classes in BASE_NATURE.items():
        try:
            t = pq.read_table(f"{data}/{theme}.parquet", columns=["class", "names"]).to_pydict()
        except FileNotFoundError:
            continue
        tot, named = Counter(), Counter()
        for c, n in zip(t["class"], t["names"], strict=True):
            if c in classes:
                tot[c] += 1
                named[c] += bool((n or {}).get("primary"))
        out[theme] = {c: (tot[c], named[c]) for c in classes}
    return out


# ---------- rendering ----------
def render(recs, release, tag, base, info, local=None):
    """tag(ds) -> how a dataset is shown ('A' in the public report, 'A = real name' in the local one).
    info: the counts load_places returns. local: True for the local report, None for the public one."""
    L = []
    n = len(recs)
    allc = summarise(recs)
    by_cat = {c: [r for r in recs if r["cat"] == c] for c in ORDER}
    S = {c: summarise(by_cat[c]) for c in ORDER}
    L += [f"# Places spike #55: {'LOCAL detailed report (git-ignored, has names)' if local else 'Braga box, aggregate report'}", "",
          f"Release `{release}`, box `{','.join(map(str, BOX))}`, places theme, {n} records. Generated by `places_spike.py`; "
          "numbers only." + ("" if local else " Sources are letters, ordered by number of records."), "",
          "Method: a record is a place point inside the box. Address, website and phone are only present/absent flags. "
          f"Confidence buckets are cumulative ({', '.join('>=' + str(t) for t in CONF_STEPS)}); `net` also drops the records marked "
          f"permanently closed. A probable duplicate has the same normalised name (lower case, no accents, letters and digits only) "
          f"within {DUP_METRES:g} m of another record; `extra` is the number to remove (all but one of each group). "
          f"Duplicate search was cut in {info['capped']} dense neighbourhoods.", "",
          "## 1. Per category", "",
          "| category | total | address | website | phone |", "|---|---|---|---|---|"]
    for c in ORDER + ("all",):
        s, m = (allc, "all") if c == "all" else (S[c], c)
        L.append(f"| {m} ({PT.get(m, 'tudo')}) | {s['n']} | {cell(s['addr'], s['n'])} | {cell(s['web'], s['n'])} | {cell(s['phone'], s['n'])} |")
    L += ["", "| category | conf >=0.5 | >=0.7 | >=0.9 | no conf | net >=0.7 | perm. closed | temp. closed | closed, conf >=0.7 | dup. records | dup. extra |",
          "|---|---|---|---|---|---|---|---|---|---|---|"]
    for c in ORDER + ("all",):
        s, m = (allc, "all") if c == "all" else (S[c], c)
        k = s["n"]
        L.append(f"| {m} | {cell(s['c50'], k)} | {cell(s['c70'], k)} | {cell(s['c90'], k)} | {s['conf_none']} | {cell(s['net70'], k)} | "
                 f"{s['perm']} | {s['temp']} | {s['perm_c70']} | {s['dup']} | {s['dup_extra']} |")

    exc = info["excluded"]
    if info["include_private"]:
        L += ["", "Private lodging (holiday homes and private lodging; personal data of the hosts) is INCLUDED in all numbers "
              "(`--include-private-lodging`)."]
    else:
        L += ["", f"Private lodging (holiday homes and private lodging; personal data of the hosts) is EXCLUDED by default and is not in any "
              f"number above: {sum(exc.values())} records left out (by the category they would have had: "
              f"{', '.join(f'{c} {exc[c]}' for c in ORDER if exc[c]) or 'none'}; by source label: "
              f"{', '.join(f'{lab} {k}' for lab, k in info['excluded_labels'].most_common()) or 'none'})."]
    L += ["", "Source labels inside the stay category (taxonomy vocabulary):", "", "| source label | records | conf >=0.7 |", "|---|---|---|"]
    for lab, k in Counter(r["label"] for r in by_cat["stay"]).most_common():
        L.append(f"| {lab} | {k} | {sum(conf_flags(r['conf'])[1] for r in by_cat['stay'] if r['label'] == lab)} |")

    # sources
    dcount = Counter(d for r in recs for d in r["ds"])
    dorder = [d for d, _ in sorted(dcount.items(), key=lambda kv: (-kv[1], tag(kv[0])))]
    L += ["", "## 2. Sources (provenance)", "",
          "Every record lists the datasets it comes from; the aggregator's own confidence entry is not counted as a source. "
          "A record that carries a dataset counts once for it.", "",
          "| source | records | share | address | website | phone | conf >=0.7 | perm. closed |", "|---|---|---|---|---|---|---|---|"]
    for d, k in sorted(dcount.items(), key=lambda kv: (-kv[1], tag(kv[0]))):
        s = summarise([r for r in recs if d in r["ds"]])
        L.append(f"| {tag(d)} | {k} | {pct(k, n)} | {pct(s['addr'], k)} | {pct(s['web'], k)} | {pct(s['phone'], k)} | {pct(s['c70'], k)} | {s['perm']} |")
    nsrc = Counter(len(r["ds"]) for r in recs)
    pairs = Counter(tuple(sorted(tag(d) for d in r["ds"])) for r in recs if len(r["ds"]) > 1)
    L += ["", f"Overlap: records with 0 sources {nsrc[0]}, 1 source {nsrc[1]}, 2 sources {nsrc[2]}, 3 or more {sum(v for k, v in nsrc.items() if k >= 3)}; "
          f"more than one source: {cell(sum(v for k, v in nsrc.items() if k > 1), n)}.", "",
          "Combinations (records): " + ("; ".join(f"{'+'.join(k)}: {v}" for k, v in pairs.most_common()) or "none") + ".", "",
          "| category | " + " | ".join(tag(d) for d in dorder) + " |",
          "|---|" + "---|" * len(dcount)]
    for c in ORDER:
        L.append(f"| {c} | " + " | ".join(str(sum(d in r["ds"] for r in by_cat[c])) for d in dorder) + " |")

    # nature
    nat = Counter(r["label"] for r in by_cat["nature"])
    L += ["", "## 3. Nature (the category that worries us)", "",
          f"{len(by_cat['nature'])} records mapped to nature ({pct(len(by_cat['nature']), n)} of all). By source label "
          "(the label is the place taxonomy vocabulary, not a provider name):", "",
          "| source label | records | conf >=0.7 | with a name | address | phone |", "|---|---|---|---|---|---|"]
    for lab, k in nat.most_common():
        rs = [r for r in by_cat["nature"] if r["label"] == lab]
        s = summarise(rs)
        L.append(f"| {lab} | {k} | {s['c70']} | {sum(bool(r['name']) for r in rs)} | {s['addr']} | {s['phone']} |")
    L += ["", "Nature words as whole words in the name of any record (a hint of nature filed under another category; "
          "a word in a name is not proof that the place is nature):", "",
          "| word | records | mapped to nature | mapped to other categories | conf >=0.7 (not nature) |", "|---|---|---|---|---|"]
    for w in NATURE_WORDS:
        hit = [r for r in recs if w in r["words"]]
        out = [r for r in hit if r["cat"] != "nature"]
        L.append(f"| {w} | {len(hit)} | {len(hit) - len(out)} | {len(out)} | {sum(conf_flags(r['conf'])[1] for r in out)} |")
    if base:
        L += ["", "Complement from other themes in the same release (counts of features; polygons and lines, not points; "
              "other licence terms, see the README): `named` = has a primary name.", "", "| theme | class | features | named |", "|---|---|---|---|"]
        for theme, rows in base.items():
            for c, (tot, named) in rows.items():
                L.append(f"| {theme} | {c} | {tot} | {named} |")
    oth = by_cat["other"]
    L += ["", "## 4. Mapping", "",
          f"`other` holds {cell(len(oth), n)} of the records; {sum(r['label'] == '(no category)' for r in oth)} of them have no category at all. "
          "The mapping table is `CATEGORY_MAP` in `places_spike.py`."]

    if local:
        L += ["", "## 5. LOCAL ONLY: sources and licences", "",
              "Licence = the `license` field the records carry for that dataset (release metadata); `unknown` when the field is empty. "
              "Cross-checked with the attribution page of the release documentation (see the README).", "",
              "| source | licence values on the records | records |", "|---|---|---|"]
        for d, k in sorted(dcount.items(), key=lambda kv: (-kv[1], tag(kv[0]))):
            lc = Counter(v for r in recs if d in r["ds"] for v in r["lic"][d])
            L.append(f"| {tag(d)} | {md_text(', '.join(sorted(lc)))} | {k} |")
        L += ["", "## 6. LOCAL ONLY: the 40 biggest source labels that fell into `other` (fix `CATEGORY_MAP` with these)", "",
              "| source label | records |", "|---|---|"]
        L += [f"| {lab} | {k} |" for lab, k in Counter(r["label"] for r in oth).most_common(40)]
        L += ["", "## 7. LOCAL ONLY: samples", "",
              f"{SAMPLES} random names per category (fixed seed), all records, so junk is visible. Name, mapped category, source label, confidence. "
              "Business names can look like personal names: this file never leaves your machine. Names are cleaned "
              "(no control characters, backticks, pipes, brackets) and fenced in a code block, so no link or image is rendered.", ""]
        rnd = random.Random(55)
        for c in ORDER:
            named = [r for r in by_cat[c] if r["name"]]
            L += [f"### {c} ({PT[c]})", "", "```text"]
            for r in rnd.sample(named, min(SAMPLES, len(named))):
                L.append(f"{md_text(r['name'])} | {c} | {r['label']} | conf {'none' if r['conf'] is None else format(r['conf'], '.2f')}")
            L += ["```", ""]
    return "\n".join(L) + "\n"


def check_names(words_file, root):
    """Check mode: exit 1 (naming only files, never words) if a provider word is in any non-local file under root."""
    with open(words_file, encoding="utf-8") as f:
        words = [w.strip() for w in f if w.strip()]
    if not words:
        raise SystemExit("check refused: the words file is empty")
    bad, seen = find_leaky_files(root, words)
    if seen == 0:
        raise SystemExit("check refused: no file to check")
    if bad:
        raise SystemExit(f"check FAILED: provider words found in {len(bad)} of {seen} files: " + ", ".join(sorted(os.path.basename(b) for b in bad)))
    print(f"check ok: {len(words)} words, none found in {seen} files")


def analyse(a):
    with open(f"{a.data}/place.parquet.state", encoding="utf-8") as f:
        release = check_release(json.load(f).get("last_release"))
    recs, secrets, info = load_places(f"{a.data}/place.parquet", a.include_private_lodging)
    base = load_base(a.data)
    letters = assign_letters(Counter(d for r in recs for d in r["ds"]))
    pub = render(recs, release, lambda d: letters[d], base, info)
    found = leaks(pub, secrets)
    if found:  # the anonymiser must never let a provider or dataset word through
        raise SystemExit(f"public report refused: {len(found)} provider word(s) found")
    loc = render(recs, release, lambda d: f"{letters[d]} = {md_text(d)}", base, info, local=True)
    for name, text in (("REPORT.md", pub), ("report.local.md", loc), ("secrets.local", "\n".join(sorted(secrets)) + "\n")):
        with open(f"{a.out}/{name}", "w", encoding="utf-8", newline="\n") as f:
            f.write(text)
    exc = info["excluded"]
    print(f"release {release}: {len(recs)} records, {len(letters)} sources, private lodging "
          f"{'included' if a.include_private_lodging else 'excluded ' + str(sum(exc.values()))} "
          f"({', '.join(f'{c} {exc[c]}' for c in ORDER if exc[c]) or 'none'}), duplicate cells cut {info['capped']}; "
          "wrote REPORT.md, report.local.md, secrets.local")


def main(argv):
    ap = argparse.ArgumentParser()
    ap.add_argument("--data")
    ap.add_argument("--out")
    ap.add_argument("--include-private-lodging", action="store_true", help="keep holiday homes and private lodging (personal data)")
    ap.add_argument("--check-names", metavar="WORDS_FILE", help="check mode: fail if a word of the file is in a non-local file of --root")
    ap.add_argument("--root")
    a = ap.parse_args(argv)
    if a.check_names:
        if not a.root:
            raise SystemExit("check refused: --root is required")
        return check_names(a.check_names, a.root)
    if not (a.data and a.out):
        raise SystemExit("--data and --out are required")
    return analyse(a)


if __name__ == "__main__":
    try:
        main(sys.argv[1:])
    except SystemExit:
        raise
    except Exception as e:  # never print the message: it could carry a value from the data
        print(f"error: {type(e).__name__}")
        sys.exit(1)
