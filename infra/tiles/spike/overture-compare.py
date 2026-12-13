"""Spike: compare building heights of the local basemap (T1) with Overture buildings, for the Braga box.

Offline (run with --network none). Inputs:
  /t1/t1-pieces.ndjson, /t1/t1-poi-pairs.ndjson   written by buildings.mjs with EXPORT_DIR set
  /ov/building.parquet, /ov/building_part.parquet  written by the official Overture CLI (GeoParquet)
Method (also printed): a building belongs to the box when the middle of its bounding box is inside; T1 pieces cut by
tile edges are merged by feature id; two footprints "match" when their intersection is at least 50% of the smaller one
(areas in degrees squared: only ratios are used, so that is fine); the best match is the largest intersection.
"""
import json
import statistics
import sys
from collections import Counter, defaultdict

import numpy as np
import pyarrow.compute as pc
import pyarrow.parquet as pq
import shapely
from shapely import STRtree

BOX = (-8.79, 41.28, -8.07, 41.80)
SE = (-8.427, 41.5503)
ZONE = (SE[0] - 0.0091, SE[1] - 0.0068, SE[0] + 0.0091, SE[1] + 0.0068)  # same picture as the SVG, about 1.5 km
FLOOR_M = 3.0  # estimate: metres per floor, used only where marked "floors"
MIN_OVERLAP = 0.5
PUBLIC = {"townhall", "school", "university", "college", "library", "museum", "hospital", "clinic", "police", "fire_station",
          "post_office", "place_of_worship", "kindergarten", "theatre", "arts_centre", "courthouse", "stadium", "sports_centre",
          "nursing_home", "monastery", "convent", "archive", "marketplace"}


def pct(a, b):
    return f"{100 * a / b:.1f}%" if b else "n/a"


def centre_in(bounds, box):
    cx, cy = (bounds[:, 0] + bounds[:, 2]) / 2, (bounds[:, 1] + bounds[:, 3]) / 2
    return (cx >= box[0]) & (cx <= box[2]) & (cy >= box[1]) & (cy <= box[3])


def make_valid(g):
    bad = ~shapely.is_valid(g)
    if bad.any():
        g = g.copy()
        g[bad] = shapely.make_valid(g[bad])
    return g


def match(src, dst, tree):
    """For every geometry in src: index of the best-overlapping geometry in dst (tree), or -1."""
    i_s, i_d = tree.query(src, predicate="intersects")
    inter = shapely.area(shapely.intersection(src[i_s], dst[i_d]))
    small = np.minimum(shapely.area(src[i_s]), shapely.area(dst[i_d]))
    ok = (small > 0) & (inter / np.where(small > 0, small, 1) >= MIN_OVERLAP)
    best = -np.ones(len(src), dtype=int)
    best_i = np.zeros(len(src))
    for s, d, v in zip(i_s[ok], i_d[ok], inter[ok]):
        if v > best_i[s]:
            best[s], best_i[s] = d, v
    return best


# --- Overture ---
def load_ov(path):
    t = pq.read_table(path, columns=["id", "height", "min_height", "num_floors", "subtype", "class", "sources", "geometry"]
                      if "building.parquet" in path else ["id", "height", "min_height", "num_floors", "geometry"])
    g = make_valid(shapely.from_wkb(t["geometry"].to_numpy(zero_copy_only=False)))
    inside = centre_in(shapely.bounds(g), BOX)
    t = t.filter(pa_mask(inside))
    return t, g[inside]


def pa_mask(m):
    import pyarrow as pa
    return pa.array(m)


def stats_h(vals):
    v = sorted(x for x in vals if x is not None)
    if not v:
        return "n/a"
    return f"min={v[0]:g} median={statistics.median(v):g} p90={v[int(0.9 * (len(v) - 1))]:g} max={v[-1]:g}"


print("method: bbox-centre membership; T1 pieces merged by id; footprints match when overlap >= 50% of the smaller; floors*3 m is an ESTIMATE")
ov_t, ov_g = load_ov("/ov/building.parquet")
n_ov = ov_t.num_rows
ov = {k: ov_t[k].to_pylist() for k in ("height", "min_height", "num_floors", "subtype", "class", "sources")}
ov_h = [h is not None for h in ov["height"]]
ov_f = [f is not None for f in ov["num_floors"]]
print(f"\n== D1. Overture 'building' inside the box: {n_ov} (release 2026-11-18.0)")
print(f"with height: {sum(ov_h)} ({pct(sum(ov_h), n_ov)}); with num_floors: {sum(ov_f)} ({pct(sum(ov_f), n_ov)}); "
      f"with min_height: {sum(x is not None for x in ov['min_height'])} ({pct(sum(x is not None for x in ov['min_height']), n_ov)})")
hf = [a or b for a, b in zip(ov_h, ov_f)]
print(f"with height OR num_floors (floors*{FLOOR_M:g} m, estimate): {sum(hf)} ({pct(sum(hf), n_ov)})")
hs = [h for h in ov["height"] if h is not None]
print(f"height: {stats_h(hs)}; <=0: {sum(h <= 0 for h in hs)}; >150: {sum(h > 150 for h in hs)}; null: {n_ov - len(hs)}")
fl = [f for f in ov["num_floors"] if f is not None]
print(f"num_floors: {stats_h(fl)}; <=0: {sum(f <= 0 for f in fl)}")
ds = Counter()
ds_h = Counter()
for src, hh in zip(ov["sources"], ov_h):
    names = {s["dataset"] for s in (src or [])}
    for d in names:
        ds[d] += 1
        if hh:
            ds_h[d] += 1
print("datasets that appear in the sources of a building (n, with height): " + "; ".join(f"{d}: {n}, {ds_h[d]}" for d, n in ds.most_common(6)))
for key in ("subtype", "class"):
    cnt, ch, cf = Counter(), Counter(), Counter()
    for k, hh, ff in zip(ov[key], ov_h, ov_f):
        k = k or "(none)"
        cnt[k] += 1
        ch[k] += hh
        cf[k] += (hh or ff)
    print(f"by {key} (n, % height, % height-or-floors): " + "; ".join(f"{k}: {n}, {pct(ch[k], n)}, {pct(cf[k], n)}" for k, n in cnt.most_common(14 if key == "class" else 12)))
bp_t, bp_g = load_ov("/ov/building_part.parquet")
bp_h = [h is not None for h in bp_t["height"].to_pylist()]
bp_f = [f is not None for f in bp_t["num_floors"].to_pylist()]
print(f"Overture 'building_part' inside the box: {bp_t.num_rows}; with height {pct(sum(bp_h), len(bp_h))}; with num_floors {pct(sum(bp_f), len(bp_f))}")

# --- T1 ---
pieces = defaultdict(list)
props = {}
for line in open("/t1/t1-pieces.ndjson"):
    r = json.loads(line)
    key = (r["k"], r["i"])
    pieces[key].append(shapely.Polygon(r["g"][0], r["g"][1:]))
    props[key] = (r["h"], r["m"])
keys, geoms = list(pieces), []
for k in keys:
    p = pieces[k]
    geoms.append(p[0] if len(p) == 1 else shapely.union_all(make_valid(np.array(p, dtype=object))))
t1_g = make_valid(np.array(geoms, dtype=object))
inside = centre_in(shapely.bounds(t1_g), BOX)
keys = [k for k, m in zip(keys, inside) if m]
t1_g = t1_g[inside]
is_b = np.array([k[0] == "building" for k in keys])
b_idx = np.where(is_b)[0]
print(f"\n== T1 unique features inside the box: {len(keys)} (building {len(b_idx)}, building_part {len(keys) - len(b_idx)})")

# --- D2. join, T1 'building' vs Overture 'building' ---
tg = t1_g[b_idx]
ov_tree, t1_tree = STRtree(ov_g), STRtree(tg)
m_t1 = match(tg, ov_g, ov_tree)  # T1 -> Overture
m_ov = match(ov_g, tg, t1_tree)  # Overture -> T1
t1_h = np.array([props[keys[i]][0] is not None for i in b_idx])
ov_h_a = np.array(ov_h)
ov_f_a = np.array(ov_f)
ov_hv = np.array([h if h is not None else np.nan for h in ov["height"]])
zone = centre_in(shapely.bounds(tg), ZONE)
ov_zone = centre_in(shapely.bounds(ov_g), ZONE)


def block(label, sel):
    n = int(sel.sum())
    mt = m_t1[sel]
    has = mt >= 0
    t1h = t1_h[sel]
    ovh = np.where(has, ov_h_a[np.where(has, mt, 0)], False)
    ovf = np.where(has, ov_f_a[np.where(has, mt, 0)], False)
    print(f"-- {label}: T1 buildings n={n}")
    print(f"   with a matching Overture footprint: {int(has.sum())} ({pct(int(has.sum()), n)}); without: {n - int(has.sum())} ({pct(n - int(has.sum()), n)})")
    print(f"   T1 height: {int(t1h.sum())} ({pct(int(t1h.sum()), n)})")
    print(f"   T1 or Overture height: {int((t1h | ovh).sum())} ({pct(int((t1h | ovh).sum()), n)})")
    print(f"   T1 or Overture height or Overture floors*3 (estimate): {int((t1h | ovh | ovf).sum())} ({pct(int((t1h | ovh | ovf).sum()), n)})")
    print(f"   unmatched T1 buildings that have a T1 height: {int((~has & t1h).sum())} of {int((~has).sum())}")


block("whole box", np.ones(len(b_idx), dtype=bool))
block("centre (1.5 km around the Se)", zone)
both = (m_t1 >= 0) & t1_h & np.where(m_t1 >= 0, ov_h_a[np.where(m_t1 >= 0, m_t1, 0)], False)
if both.any():
    a = np.array([props[keys[b_idx[i]]][0] for i in np.where(both)[0]], dtype=float)
    b = ov_hv[m_t1[both]]
    d = np.abs(a - b)
    print(f"-- agreement where both have a height: n={int(both.sum())}; median |diff| {np.median(d):.1f} m; within 1 m: {pct(int((d <= 1).sum()), len(d))}; within 3 m: {pct(int((d <= 3).sum()), len(d))}")
unm = m_ov < 0
print(f"-- Overture buildings without a T1 footprint: {int(unm.sum())} of {n_ov} ({pct(int(unm.sum()), n_ov)}); of those, with height {pct(int((unm & ov_h_a).sum()), int(unm.sum()))}, with height or floors {pct(int((unm & (ov_h_a | ov_f_a)).sum()), int(unm.sum()))}")
print(f"   (centre zone) Overture buildings {int(ov_zone.sum())}, without T1 footprint {int((unm & ov_zone).sum())}; T1 buildings {int(zone.sum())}")
# a footprint set made of T1 plus the Overture-only buildings, height from T1 first, then Overture
only = unm
t1_or = t1_h | np.where(m_t1 >= 0, ov_h_a[np.where(m_t1 >= 0, m_t1, 0)], False)
tot = len(b_idx) + int(only.sum())
print(f"-- union footprint set (T1 + Overture-only): {tot} buildings; height from T1 or Overture: {int(t1_or.sum() + (only & ov_h_a).sum())} ({pct(int(t1_or.sum() + (only & ov_h_a).sum()), tot)}); "
      f"plus floors*3 estimate: {int((t1_or | np.where(m_t1 >= 0, ov_f_a[np.where(m_t1 >= 0, m_t1, 0)], False)).sum() + (only & (ov_h_a | ov_f_a)).sum())}")

# --- D3. public and religious buildings: (building, POI) pairs of T1 ---
key_to_row = {keys[i]: j for j, i in enumerate(b_idx)}
tot_p = hp_t1 = hp_u = hp_f = nomatch = 0
per_ov = defaultdict(lambda: [0, 0, 0])  # Overture subtype/class -> n, with height, with height or floors
for line in open("/t1/t1-poi-pairs.ndjson"):
    r = json.loads(line)
    if r["k"] not in PUBLIC:
        continue
    j = key_to_row.get(("building", r["b"]))
    if j is None:
        continue
    tot_p += 1
    t1h = r["h"] is not None
    o = m_t1[j]
    ovh = bool(o >= 0 and ov_h_a[o])
    ovf = bool(o >= 0 and ov_f_a[o])
    nomatch += o < 0
    hp_t1 += t1h
    hp_u += (t1h or ovh)
    hp_f += (t1h or ovh or ovf)
print(f"\n== D3. T1 building-POI pairs of public/religious kinds: {tot_p}")
print(f"   T1 height: {hp_t1} ({pct(hp_t1, tot_p)}); T1 or Overture height: {hp_u} ({pct(hp_u, tot_p)}); plus floors*3 (estimate): {hp_f} ({pct(hp_f, tot_p)}); no Overture footprint: {nomatch}")
cnt = defaultdict(lambda: [0, 0, 0])
for st, cl, hh, ff in zip(ov["subtype"], ov["class"], ov_h, ov_f):
    for lab in (st, cl):
        if lab in ("religious", "civic", "education", "medical", "entertainment", "government", "agricultural", "commercial", "service", "transportation",
                   "church", "cathedral", "chapel", "monastery", "temple", "hospital", "school", "university", "kindergarten", "college", "fire_station", "stadium", "museum"):
            c = cnt[lab]
            c[0] += 1
            c[1] += hh
            c[2] += (hh or ff)
print("   Overture by subtype/class, public/religious-related only (n, % height, % height-or-floors): " + "; ".join(
    f"{k}: {v[0]}, {pct(v[1], v[0])}, {pct(v[2], v[0])}" for k, v in sorted(cnt.items(), key=lambda kv: -kv[1][0])[:16]))
