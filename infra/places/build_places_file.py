"""Issue #59: builds the NDJSON file of real places that `backend/cmd/places-import` (#58) loads.

Offline (run with --network none). Input: <data>/place.parquet (the official CLI, GeoParquet, bbox filter) and its .state
file. Output: one file of records (the contract is `importer.Record`, see backend/README.md), the same input giving the
same bytes. Stdout: counts only. No name, id, coordinate or provider word is ever printed.

What it does: keeps open places with enough confidence in a category of `category_map.txt` (the single source of the
taxonomy, #57), leaves out private lodging (ADR 0008), counts every value the importer would refuse, joins obvious
duplicates (same category, equal or almost equal name, short distance; each member must satisfy the rule against the
SURVIVOR, never against another member), and writes the survivors sorted by id.
Phones, websites and addresses are never read: the importer has no field for them.
"""
import argparse
import hashlib
import json
import math
import os
import re
import sys
import tempfile
import unicodedata
from collections import Counter, defaultdict
from difflib import SequenceMatcher

BOX = (-8.79, 41.28, -8.07, 41.80)  # the box of the importer (places.DefaultBox) and of the tiles
MIN_CONF, MIN_CONF_NATURE = 0.7, 0.5
EXACT_M, NEAR_M = 50.0, 25.0  # same name within 50 m; almost the same name within 25 m
NEAR_RATIO, NEAR_MIN_LEN = 0.92, 8
MAX_AFFECTED = 0.01  # more than 1% of the candidates with a value the importer would refuse: stop
MAX_SOURCES = 8
COS_LAT = math.cos(math.radians(41.54))
M_PER_DEG = 111_320.0
CATEGORIES = ("eat", "cafe", "nature", "culture", "stay", "do")
# ADR 0008. A test compares this with PrivateLodgingLabels in backend/internal/places/mapping.go.
PRIVATE_LODGING = ("guest_house", "holiday_rental_home", "private_lodging")

# The patterns of backend/internal/places/validate.go (a test compares them).
LABEL_RE = re.compile(r"[a-z0-9_]{1,64}")
VALUE_RE = re.compile(r"[A-Za-z0-9._:/+-]{1,128}")  # sources: dataset, id, license
KEY_RE = re.compile(r"[A-Za-z0-9._:-]{1,128}")  # source_key, source_record_id
OUT_KEYS = ("source_key", "source_record_id", "name", "lon", "lat", "label", "hierarchy", "confidence", "operating_status", "sources")


def norm_name(s):
    """Lower case, no accents, letters and digits only. Same as places_spike.norm_name (a test compares them)."""
    s = unicodedata.normalize("NFKD", s or "").casefold()
    s = "".join(ch for ch in s if not unicodedata.combining(ch))
    return re.sub(r"[\W_]+", "", s)


def load_category_map(path):
    """The mapping file of the Go side: '<label> <category>' per line, '#' starts a comment."""
    m = {}
    with open(path, encoding="utf-8") as f:
        for n, line in enumerate(f, 1):
            parts = line.split("#", 1)[0].split()
            if not parts:
                continue
            if len(parts) != 2 or not LABEL_RE.fullmatch(parts[0]) or parts[0] in m:
                raise SystemExit(f"refused: the category map is not valid (line {n})")
            m[parts[0]] = parts[1]
    return m


def category_of(label, hierarchy, cmap):
    """The importer's rule: the first mapped label walking from the primary label up the hierarchy."""
    for lab in [label] + list(reversed(hierarchy or [])):
        if lab in cmap:
            return cmap[lab]
    return "other"


def why_invalid(value, regex):
    """None if the value is fine, else a short reason with no part of the value (code points of the offending characters)."""
    if not isinstance(value, str) or value == "":
        return "empty"
    if len(value) > 128:
        return "too_long"
    if regex.fullmatch(value):
        return None
    bad = sorted({f"U+{ord(c):04X}" for c in value if not regex.fullmatch(c)})
    return "chars:" + ",".join(bad[:5])


def clean_sources(entries, invalid):
    """The valid, distinct entries {dataset,id,license} in file order. Every invalid value is counted in `invalid`
    (keyed by field and reason); returns (entries, number of invalid values)."""
    out, bad, seen = [], 0, set()
    for e in entries or []:
        if e.get("record_id") is None:  # the aggregator's own confidence entry, not a data source
            continue
        if not e.get("license"):
            invalid[("source_license", "missing_written_as_unknown")] += 1  # counted, but not an affected record: the value is not wrong
        ent = {"dataset": e.get("dataset"), "id": e.get("record_id"), "license": e.get("license") or "unknown"}
        reasons = [(f, why_invalid(ent[f], VALUE_RE)) for f in ("dataset", "id", "license")]
        reasons = [(f, r) for f, r in reasons if r]
        for f, r in reasons:
            invalid[(f"source_{f}", r)] += 1
        if reasons:
            bad += len(reasons)
            continue
        key = (ent["dataset"], ent["id"], ent["license"])
        if key not in seen:
            seen.add(key)
            out.append(ent)
    return out, bad


def read_places(data, cmap, counts, invalid):
    """The candidates (dicts) and the counts of what was left out, by reason. Phones, websites and addresses are not read."""
    import pyarrow.parquet as pq
    import shapely

    t = pq.read_table(f"{data}/place.parquet", columns=["id", "geometry", "names", "confidence", "operating_status", "taxonomy", "sources"])
    g = shapely.from_wkb(t["geometry"].to_numpy(zero_copy_only=False))
    xs, ys = shapely.get_x(g).tolist(), shapely.get_y(g).tolist()
    col = {k: t[k].to_pylist() for k in t.schema.names if k != "geometry"}
    counts["rows"] = t.num_rows
    out = []
    for i in range(t.num_rows):
        tax = col["taxonomy"][i] or {}
        label, hier = tax.get("primary") or "", list(tax.get("hierarchy") or [])
        if any(lab in PRIVATE_LODGING for lab in [label] + hier):
            counts["left_out:private_lodging"] += 1
            continue
        status = col["operating_status"][i]
        if status in ("permanently_closed", "temporarily_closed"):
            counts[f"left_out:{status}"] += 1
            continue
        if status is None:
            # The data almost never says "open" (it is absent for ~99% of the records); only the closed ones are marked. Absent is
            # written as "open" because the importer accepts nothing else, and it is counted apart so the figure is visible.
            pass  # counted for the places that are written (build)
        elif status != "open":
            counts["left_out:unknown_status"] += 1
            continue
        if not label:
            counts["left_out:no_label"] += 1
            continue
        if not all(isinstance(lab, str) and LABEL_RE.fullmatch(lab) for lab in [label] + hier):
            counts["left_out:invalid_label"] += 1
            continue
        cat = category_of(label, hier, cmap)
        if cat not in CATEGORIES:
            counts["left_out:category_not_importable"] += 1
            continue
        conf = col["confidence"][i]
        if conf is None or not 0 <= conf <= 1:
            counts["left_out:missing_confidence"] += 1
            continue
        if conf < (MIN_CONF_NATURE if cat == "nature" else MIN_CONF):
            counts["left_out:low_confidence"] += 1
            continue
        lon, lat = xs[i], ys[i]
        if not (BOX[0] <= lon <= BOX[2] and BOX[1] <= lat <= BOX[3]):
            counts["left_out:outside_box"] += 1
            continue
        name = " ".join(((col["names"][i] or {}).get("primary") or "").split())
        if len(norm_name(name)) < 1:
            counts["left_out:no_name"] += 1
            continue
        out.append({"absent": status is None, "id": col["id"][i], "name": name, "lon": lon, "lat": lat, "label": label, "hier": hier, "cat": cat,
                    "conf": conf, "raw_sources": col["sources"][i]})
    counts["candidates"] = len(out)
    return out


def prepare(cands, counts, invalid):
    """Validates the id and the sources of every candidate. Returns (usable records, number of affected records).
    A record is 'affected' when its id or any source value is invalid; it is written only if it still has a usable source."""
    usable, affected, seen = [], 0, set()
    # Sorted, so that which of two places with the same id is kept does not depend on the order of the file.
    for c in sorted(cands, key=lambda c: (str(c["id"]), -c["conf"], c["name"])):
        if c["id"] in seen:
            counts["left_out:duplicate_place_id"] += 1
            continue
        seen.add(c["id"])
        bad_id = why_invalid(c["id"], KEY_RE)
        if bad_id:
            invalid[("place_id", bad_id)] += 1
        srcs, nbad = clean_sources(c.pop("raw_sources"), invalid)
        # source_key has a stricter pattern than the sources values (no "/" or "+")
        srcs_ok = [s for s in srcs if KEY_RE.fullmatch(s["dataset"])]
        if len(srcs_ok) != len(srcs):
            invalid[("source_dataset", "not_a_key")] += len(srcs) - len(srcs_ok)
            nbad += len(srcs) - len(srcs_ok)
        if bad_id or nbad:
            affected += 1
        if bad_id:
            counts["left_out:invalid_place_id"] += 1
        elif not srcs_ok:
            counts["left_out:no_valid_source"] += 1
        else:
            c["sources"] = srcs_ok
            c["nn"] = norm_name(c["name"])
            usable.append(c)
    return usable, affected


def metres(a, b):
    return math.hypot((a["lon"] - b["lon"]) * COS_LAT * M_PER_DEG, (a["lat"] - b["lat"]) * M_PER_DEG)


def near_equal(a, b):
    """Almost the same name: similar enough, long enough, same primary label and the same numbers (so '... 1' and '... 2' differ)."""
    if a["label"] != b["label"] or min(len(a["nn"]), len(b["nn"])) < NEAR_MIN_LEN:
        return False
    if re.findall(r"\d+", a["nn"]) != re.findall(r"\d+", b["nn"]):
        return False
    return SequenceMatcher(None, a["nn"], b["nn"]).ratio() >= NEAR_RATIO


def cell(p):
    return math.floor(p["lon"] * COS_LAT * M_PER_DEG / EXACT_M), math.floor(p["lat"] * M_PER_DEG / EXACT_M)


def dedupe(places):
    """Greedy, without chaining. Order: higher confidence, more sources, smaller id. The first free place of that order is a
    survivor and absorbs the free places of its category that satisfy the rule AGAINST IT; a place that was absorbed is never
    a survivor and never a bridge. Returns (survivors with 'members', list of (survivor, member, rule, metres))."""
    order = sorted(places, key=lambda p: (-p["conf"], -len(p["sources"]), p["id"]))
    grid = defaultdict(list)
    for p in order:
        grid[(p["cat"],) + cell(p)].append(p)
    taken, merges, survivors = set(), [], []
    for s in order:
        if s["id"] in taken:
            continue
        taken.add(s["id"])
        s["members"] = []
        cx, cy = cell(s)
        near = [q for dx in (-1, 0, 1) for dy in (-1, 0, 1) for q in grid.get((s["cat"], cx + dx, cy + dy), ()) if q["id"] not in taken]
        for q in sorted(near, key=lambda q: q["id"]):
            d = metres(s, q)
            if d <= EXACT_M and len(s["nn"]) >= 2 and q["nn"] == s["nn"]:
                rule = "exact"
            elif d <= NEAR_M and near_equal(s, q):
                rule = "near"
            else:
                continue
            taken.add(q["id"])
            s["members"].append(q)
            merges.append((s, q, rule, d))
        survivors.append(s)
    return survivors, merges


def cross_category(places):
    """Same normalised name within EXACT_M but different categories: not joined, only counted (pairs, places involved)."""
    groups = defaultdict(list)
    for p in places:
        if len(p["nn"]) >= 2:
            groups[p["nn"]].append(p)
    pairs, involved = 0, set()
    for g in groups.values():
        if len(g) < 2:
            continue
        cells = defaultdict(list)
        for p in g:
            cells[cell(p)].append(p)
        for p in g:
            cx, cy = cell(p)
            for dx in (-1, 0, 1):
                for dy in (-1, 0, 1):
                    for q in cells.get((cx + dx, cy + dy), ()):
                        if p["id"] < q["id"] and p["cat"] != q["cat"] and metres(p, q) <= EXACT_M:
                            pairs += 1
                            involved.update((p["id"], q["id"]))
    return pairs, len(involved)


def to_record(s, counts):
    """The output line of a survivor: the survivor's own sources first (so source_key = sources[0].dataset), then the rest
    of the group, sorted, at most MAX_SOURCES. What does not fit is counted."""
    head = s["sources"][0]
    rest = {(e["dataset"], e["id"], e["license"]) for m in [s] + s["members"] for e in m["sources"]} - {(head["dataset"], head["id"], head["license"])}
    entries = [head] + [{"dataset": d, "id": i, "license": lic} for d, i, lic in sorted(rest)]
    if len(entries) > MAX_SOURCES:
        counts["sources_cut"] += len(entries) - MAX_SOURCES
        entries = entries[:MAX_SOURCES]
    return {"source_key": head["dataset"], "source_record_id": s["id"], "name": s["name"], "lon": s["lon"], "lat": s["lat"],
            "label": s["label"], "hierarchy": s["hier"], "confidence": s["conf"], "operating_status": "open", "sources": entries}


def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for block in iter(lambda: f.read(1 << 20), b""):
            h.update(block)
    return h.hexdigest()


def write_atomic(path, data, mode="w"):
    d = os.path.dirname(os.path.abspath(path))
    fd, tmp = tempfile.mkstemp(dir=d, prefix=".tmp-")
    try:
        with os.fdopen(fd, mode, encoding="utf-8", newline="\n") as f:
            f.write(data)
        os.replace(tmp, path)
    except BaseException:
        os.unlink(tmp)
        raise


def build(data, cmap, merges_out=None):
    """Returns (lines, report). Raises SystemExit (message without values) when too many values are invalid."""
    counts, invalid = Counter(), Counter()
    cands = read_places(data, cmap, counts, invalid)
    usable, affected = prepare(cands, counts, invalid)
    counts["affected_records"] = affected
    report = {"counts": counts, "invalid": invalid}
    if cands and affected / len(cands) > MAX_AFFECTED:
        report["stopped"] = True
        return None, report
    pairs, involved = cross_category(usable)
    counts["cross_category_pairs"], counts["cross_category_places"] = pairs, involved
    survivors, merges = dedupe(usable)
    for _, _, rule, _ in merges:
        counts[f"merged:{rule}"] += 1
    counts["written"] = len(survivors)
    for s in survivors:
        counts[f"written:{s['cat']}"] += 1
        counts["written_status_absent_as_open"] += s["absent"]
    survivors.sort(key=lambda s: s["id"])
    lines = [json.dumps(to_record(s, counts), ensure_ascii=False, separators=(",", ":")) for s in survivors]
    report["merges"] = merges
    return lines, report


def print_report(report, release, in_sha, out_sha):
    c = report["counts"]
    print(f"release {release}  input_sha256 {in_sha}")
    for k in sorted(c):
        print(f"{k}: {c[k]}")
    for (field, reason), n in sorted(report["invalid"].items()):
        print(f"invalid_value {field} {reason}: {n}")
    if report.get("stopped"):
        print(f"STOPPED: more than {MAX_AFFECTED:.0%} of the candidates have a value the importer would refuse; no file written")
    elif out_sha:
        print(f"output_sha256 {out_sha}")


def write_merges(path, merges, limit=200):
    """LOCAL file with names (never in git, never printed): a sample of the joins, to eyeball them."""
    rows = []
    for s, q, rule, d in merges[:limit]:
        ratio = SequenceMatcher(None, s["nn"], q["nn"]).ratio()
        rows.append("\t".join((s["cat"], rule, f"{d:.0f}m", f"{ratio:.3f}", s["name"].replace("\t", " "), q["name"].replace("\t", " "))))
    write_atomic(path, "\n".join(rows) + "\n")


def main(argv):
    ap = argparse.ArgumentParser()
    ap.add_argument("--data", required=True, help="folder with place.parquet and place.parquet.state")
    ap.add_argument("--category-map", required=True)
    ap.add_argument("--out", required=True)
    ap.add_argument("--merges-out", help="local file with a sample of the joins (names!), never versioned")
    a = ap.parse_args(argv)
    for old in (a.out, a.merges_out):  # a stopped or failed run must not leave the file of an earlier run to be picked up
        if old and os.path.exists(old):
            os.unlink(old)
    cmap = load_category_map(a.category_map)
    lines, report = build(a.data, cmap)
    try:
        with open(f"{a.data}/place.parquet.state", encoding="utf-8") as f:
            release = re.search(r"\d{4}-\d{2}-\d{2}\.\d+", f.read())
        release = release.group(0) if release else "unknown"
    except OSError:
        release = "unknown"
    in_sha = sha256(f"{a.data}/place.parquet")
    if lines is None:
        print_report(report, release, in_sha, None)
        return 3
    write_atomic(a.out, "".join(line + "\n" for line in lines))
    if a.merges_out:
        write_merges(a.merges_out, report["merges"])
    print_report(report, release, in_sha, sha256(a.out))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
