"""Tests of build_places_file.py, with made-up data only (names, ids and datasets are invented). The pure logic needs only the
standard library; the tests that build a tiny Parquet file need pyarrow and shapely (skipped without them), so run all of it
with the venv python of the README:  python -B -m unittest discover -s infra/places"""
import json
import os
import re
import tempfile
import unittest
from collections import Counter
from pathlib import Path

import build_places_file as b
import places_spike as spike

try:
    import pyarrow as pa
    import pyarrow.parquet as pq
    import shapely
except ImportError:  # the bare image has none of them
    pa = None

ROOT = Path(__file__).resolve().parents[2]
CATEGORY_MAP = ROOT / "backend" / "internal" / "places" / "category_map.txt"
CMAP = b.load_category_map(CATEGORY_MAP) if CATEGORY_MAP.exists() else None
M_PER_DEG_LAT = 111_320.0


def place(pid, name, dlat_m=0.0, cat="eat", conf=0.8, label="restaurant", datasets=("zzds",), dlon_m=0.0):
    """A prepared place `dlat_m` metres north of a point in Braga. Sources are (dataset, id, license)."""
    return {"absent": False, "id": pid, "name": name, "nn": b.norm_name(name),
            "lon": -8.4 + dlon_m / (b.COS_LAT * M_PER_DEG_LAT), "lat": 41.55 + dlat_m / M_PER_DEG_LAT,
            "label": label, "hier": ["x", label], "cat": cat, "conf": conf,
            "sources": [{"dataset": d, "id": f"{pid}-{d}", "license": "CC0-1.0"} for d in datasets]}


def ids(survivors):
    return sorted(s["id"] for s in survivors)


class ContractTests(unittest.TestCase):
    """The script and the Go side must not drift apart."""

    def test_norm_name_is_the_one_of_the_spike(self):
        for s in ("Café Central", "PINGO-doce", "  ", "Pastelaria Doce Lar, Lda.", None):
            self.assertEqual(b.norm_name(s), spike.norm_name(s))

    def test_private_lodging_labels_are_the_go_ones(self):
        go = (ROOT / "backend" / "internal" / "places" / "mapping.go").read_text(encoding="utf-8")
        listed = re.search(r"privateLodgingLabels = \[\.\.\.\]string\{([^}]*)\}", go).group(1)
        self.assertEqual(sorted(re.findall(r'"([a-z_]+)"', listed)), sorted(b.PRIVATE_LODGING))

    def test_patterns_are_the_go_ones(self):
        go = (ROOT / "backend" / "internal" / "places" / "validate.go").read_text(encoding="utf-8")
        self.assertIn(f"`^{b.VALUE_RE.pattern}$`", go)
        self.assertIn(f"`^{b.KEY_RE.pattern}$`", go)
        self.assertIn("maxLabelLen         = 64", go)
        self.assertIn("`^[" + b.LABEL_RE.pattern.split("{")[0].strip("[]") + "]+$`", go)  # labels: the character set, and the 64 limit
        self.assertIn("maxSources          = 8", go)

    def test_output_keys_are_the_keys_of_the_importer_record(self):
        go = (ROOT / "backend" / "internal" / "places" / "importer" / "record.go").read_text(encoding="utf-8")
        struct = go[go.index("type Record struct"):go.index("\n}\n", go.index("type Record struct"))]
        self.assertEqual(sorted(re.findall(r'`json:"([a-z_]+)"`', struct)), sorted(b.OUT_KEYS + ("external_updated_at",)))
        for forbidden in ("phone", "website", "address", "email"):
            self.assertFalse(any(forbidden in k for k in b.OUT_KEYS))

    def test_the_six_categories_are_the_go_ones(self):
        go = (ROOT / "backend" / "internal" / "places" / "category.go").read_text(encoding="utf-8")
        listed = re.search(r"var categories = \[\.\.\.\]Category\{([^}]*)\}", go).group(1)
        self.assertEqual([c.lower() for c in re.findall(r"\w+", listed)], list(b.CATEGORIES))

    def test_the_category_map_is_read_and_walked_like_the_importer(self):
        self.assertIsNotNone(CMAP)
        self.assertEqual(b.category_of("cafe", ["food_and_drink", "cafe"], CMAP), "cafe")
        self.assertEqual(b.category_of("restaurant", ["food_and_drink", "restaurant"], CMAP), "eat")
        self.assertEqual(b.category_of("hotel", ["lodging", "hotel"], CMAP), "stay")
        self.assertEqual(b.category_of("cottage", ["lodging", "cottage"], CMAP), "unlisted_stay")  # not importable
        self.assertEqual(b.category_of("nothing_known", ["nothing_known"], CMAP), "other")


class DedupeTests(unittest.TestCase):
    def test_equal_name_within_50_m_joins_and_accents_and_case_do_not_matter(self):
        s, merges = b.dedupe([place("a", "Café Central", conf=0.9), place("b", "CAFE CENTRAL", 10), place("c", "Café Central", 49)])
        self.assertEqual(ids(s), ["a"])
        self.assertEqual([m[2] for m in merges], ["exact", "exact"])

    def test_equal_name_beyond_50_m_does_not_join(self):
        s, _ = b.dedupe([place("a", "Café Central"), place("b", "Café Central", 52)])
        self.assertEqual(ids(s), ["a", "b"])

    def test_almost_equal_name_joins_within_25_m_only(self):
        a, near, far = "Restaurante Sabor da Terra", "Restaurante Sabor da Terra!!", "Restaurante Sabor da Terraa"
        self.assertGreaterEqual(b.SequenceMatcher(None, b.norm_name(a), b.norm_name(far)).ratio(), b.NEAR_RATIO)
        s, merges = b.dedupe([place("a", a, conf=0.9), place("b", far, 20)])
        self.assertEqual((ids(s), [m[2] for m in merges]), (["a"], ["near"]))
        s, _ = b.dedupe([place("a", a, conf=0.9), place("b", far, 30)])
        self.assertEqual(ids(s), ["a", "b"])
        self.assertEqual(b.norm_name(a), b.norm_name(near))  # punctuation alone is an exact match

    def test_pastelaria_with_lda_is_below_the_limit_and_does_not_join(self):
        a, c = place("a", "Pastelaria Doce Lar", cat="cafe", label="bakery"), place("b", "Pastelaria Doce Lar Lda", 10, cat="cafe", label="bakery")
        ratio = b.SequenceMatcher(None, a["nn"], c["nn"]).ratio()
        self.assertLess(ratio, b.NEAR_RATIO)
        self.assertAlmostEqual(ratio, 0.919, places=3)
        s, _ = b.dedupe([a, c])
        self.assertEqual(ids(s), ["a", "b"])

    def test_hotel_and_hostel_do_not_join(self):
        s, _ = b.dedupe([place("a", "Hotel Braga Centro", cat="stay", label="hotel"), place("b", "Hostel Braga Centro", 5, cat="stay", label="hostel")])
        self.assertEqual(ids(s), ["a", "b"])

    def test_numbers_must_match(self):
        s, _ = b.dedupe([place("a", "Padaria Central 1"), place("b", "Padaria Central 2", 5)])
        self.assertEqual(ids(s), ["a", "b"])

    def test_short_names_never_join_almost_equal(self):
        # 7 and 8 characters: similar enough (0.933) but the shorter one is under NEAR_MIN_LEN, so no join...
        short_a, short_b = place("a", "Cafe Sol", cat="cafe", label="cafe"), place("b", "Cafe Sols", 5, cat="cafe", label="cafe")
        self.assertGreaterEqual(b.SequenceMatcher(None, short_a["nn"], short_b["nn"]).ratio(), b.NEAR_RATIO)
        self.assertEqual(ids(b.dedupe([short_a, short_b])[0]), ["a", "b"])
        # ...and the same shape one character longer does join: the length rule is what decides
        long_a, long_b = place("a", "Cafe Solar", cat="cafe", label="cafe"), place("b", "Cafe Solare", 5, cat="cafe", label="cafe")
        self.assertEqual(ids(b.dedupe([long_a, long_b])[0]), ["a"])

    def test_the_limits_hold_to_within_a_tenth_of_a_metre(self):
        self.assertEqual(ids(b.dedupe([place("a", "Loja Azul"), place("b", "Loja Azul", 49.9)])[0]), ["a"])
        self.assertEqual(ids(b.dedupe([place("a", "Loja Azul"), place("b", "Loja Azul", 50.1)])[0]), ["a", "b"])
        near = "Restaurante Sabor da Terra", "Restaurante Sabor da Terraa"
        self.assertEqual(ids(b.dedupe([place("a", near[0]), place("b", near[1], 24.9)])[0]), ["a"])
        self.assertEqual(ids(b.dedupe([place("a", near[0]), place("b", near[1], 25.1)])[0]), ["a", "b"])

    def test_same_chain_far_apart_does_not_join(self):
        s, _ = b.dedupe([place("a", "Mercearia Norte"), place("b", "Mercearia Norte", 200)])
        self.assertEqual(ids(s), ["a", "b"])

    def test_different_categories_are_not_joined(self):
        s, merges = b.dedupe([place("a", "Casa do Povo", cat="eat"), place("b", "Casa do Povo", 5, cat="cafe", label="cafe")])
        self.assertEqual((ids(s), merges), (["a", "b"], []))

    def test_no_chaining_end_survivor_only_takes_the_middle_one(self):
        # three in a line, 40 m apart: the first survives (highest confidence), takes the middle one (40 m) but NOT the last
        # one, which is 80 m from it and only close to the middle one (a place that was absorbed is not a bridge)
        line = [place("a", "Loja Azul", 0, conf=0.9), place("b", "Loja Azul", 40, conf=0.8), place("c", "Loja Azul", 80, conf=0.7)]
        s, merges = b.dedupe(line)
        self.assertEqual(ids(s), ["a", "c"])
        self.assertEqual([(m[0]["id"], m[1]["id"]) for m in merges], [("a", "b")])

    def test_no_chaining_middle_survivor_takes_both(self):
        # the middle one survives: both others are 40 m from IT, which the rule allows
        line = [place("a", "Loja Azul", 0, conf=0.7), place("b", "Loja Azul", 40, conf=0.9), place("c", "Loja Azul", 80, conf=0.8)]
        s, _ = b.dedupe(line)
        self.assertEqual(ids(s), ["b"])

    def test_survivor_order_is_confidence_then_sources_then_id(self):
        s, _ = b.dedupe([place("b", "Loja Verde", conf=0.8), place("a", "Loja Verde", 5, conf=0.8)])
        self.assertEqual(ids(s), ["a"])
        s, _ = b.dedupe([place("a", "Loja Verde", conf=0.8), place("b", "Loja Verde", 5, conf=0.8, datasets=("d1", "d2"))])
        self.assertEqual(ids(s), ["b"])
        s, _ = b.dedupe([place("a", "Loja Verde", conf=0.8), place("b", "Loja Verde", 5, conf=0.95)])
        self.assertEqual(ids(s), ["b"])

    def test_input_order_does_not_change_the_result(self):
        pts = [place("a", "Loja Azul", 0, conf=0.9), place("b", "Loja Azul", 40), place("c", "Loja Azul", 80), place("d", "Outra Coisa", 3)]
        first = ids(b.dedupe([dict(p) for p in pts])[0])
        second = ids(b.dedupe([dict(p) for p in reversed(pts)])[0])
        self.assertEqual(first, second)

    def test_cross_category_pairs_are_counted_not_joined(self):
        pts = [place("a", "Casa do Povo", cat="eat"), place("b", "Casa do Povo", 5, cat="cafe", label="cafe"),
               place("c", "Casa do Povo", 300, cat="cafe", label="cafe"), place("d", "Outro Nome", 5, cat="do", label="gym")]
        self.assertEqual(b.cross_category(pts), (1, 2))

    def test_sources_of_the_group_are_united_survivor_first_and_capped(self):
        s, _ = b.dedupe([place("a", "Loja Azul", conf=0.9, datasets=("dz",)), place("b", "Loja Azul", 5, datasets=("da", "db"))])
        rec = b.to_record(s[0], Counter())
        self.assertEqual([e["dataset"] for e in rec["sources"]], ["dz", "da", "db"])
        self.assertEqual(rec["source_key"], rec["sources"][0]["dataset"])
        many = place("a", "Loja Azul", conf=0.9, datasets=tuple(f"d{i}" for i in range(6)))
        other = place("b", "Loja Azul", 5, datasets=tuple(f"e{i}" for i in range(6)))
        counts = Counter()
        s, _ = b.dedupe([many, other])
        self.assertEqual(len(b.to_record(s[0], counts)["sources"]), b.MAX_SOURCES)
        self.assertEqual(counts["sources_cut"], 4)


class InvalidValueTests(unittest.TestCase):
    def raw(self, pid="p1", **entry):
        e = {"dataset": "zzds", "record_id": "r1", "license": "CC0-1.0"}
        e.update(entry)
        return {"id": pid, "name": "Loja", "lon": -8.4, "lat": 41.55, "label": "restaurant", "hier": ["restaurant"], "cat": "eat", "conf": 0.8,
                "raw_sources": [e]}

    def test_reasons_never_hold_the_value(self):
        self.assertIsNone(b.why_invalid("ok-1.0:a/b+c", b.VALUE_RE))
        self.assertEqual(b.why_invalid("", b.VALUE_RE), "empty")
        self.assertEqual(b.why_invalid("x" * 129, b.VALUE_RE), "too_long")
        self.assertEqual(b.why_invalid("a b=c", b.VALUE_RE), "chars:U+0020,U+003D")
        self.assertNotIn("secretword", b.why_invalid("secretword here", b.VALUE_RE))

    def test_invalid_values_are_counted_by_field_and_reason_and_the_record_is_not_written(self):
        counts, invalid = Counter(), Counter()
        usable, affected = b.prepare([self.raw(record_id="has space")], counts, invalid)
        self.assertEqual((usable, affected), ([], 1))
        self.assertEqual(dict(invalid), {("source_id", "chars:U+0020"): 1})
        self.assertEqual(counts["left_out:no_valid_source"], 1)

    def test_a_good_second_source_keeps_the_record_and_the_bad_one_is_counted(self):
        rec = self.raw(record_id="has space")
        rec["raw_sources"].append({"dataset": "zzds2", "record_id": "r2", "license": None})
        counts, invalid = Counter(), Counter()
        usable, affected = b.prepare([rec], counts, invalid)
        self.assertEqual((len(usable), affected), (1, 1))
        self.assertEqual(usable[0]["sources"], [{"dataset": "zzds2", "id": "r2", "license": "unknown"}])

    def test_dataset_with_a_slash_is_good_for_sources_but_not_for_the_key(self):
        counts, invalid = Counter(), Counter()
        usable, affected = b.prepare([self.raw(dataset="a/b")], counts, invalid)
        self.assertEqual((usable, affected), ([], 1))
        self.assertEqual(dict(invalid), {("source_dataset", "not_a_key"): 1})

    def test_a_missing_license_is_counted_and_written_as_unknown(self):
        counts, invalid = Counter(), Counter()
        usable, affected = b.prepare([self.raw(license=None)], counts, invalid)
        self.assertEqual((usable[0]["sources"][0]["license"], affected), ("unknown", 0))
        self.assertEqual(dict(invalid), {("source_license", "missing_written_as_unknown"): 1})

    def test_the_same_place_id_twice_is_counted_and_the_kept_one_does_not_depend_on_the_order(self):
        one, two = self.raw(pid="same"), self.raw(pid="same")
        two["name"] = "Outra"
        kept = []
        for order in ([one, two], [two, one]):
            counts = Counter()
            usable, _ = b.prepare([dict(c) for c in order], counts, Counter())
            self.assertEqual((len(usable), counts["left_out:duplicate_place_id"]), (1, 1))
            kept.append(usable[0]["name"])
        self.assertEqual(kept[0], kept[1])

    def test_invalid_place_id_is_counted(self):
        counts, invalid = Counter(), Counter()
        usable, affected = b.prepare([self.raw(pid="bad id")], counts, invalid)
        self.assertEqual((usable, affected, counts["left_out:invalid_place_id"]), ([], 1, 1))


@unittest.skipIf(pa is None, "needs pyarrow and shapely: run with the venv python")
class FileTests(unittest.TestCase):
    def table(self, rows):
        def src(ds, rid="r1"):
            return [{"property": "", "dataset": ds, "record_id": rid, "license": "CC0-1.0"},
                    {"property": "", "dataset": "agg", "record_id": None, "license": None}]
        return pa.table({
            "id": [r["id"] for r in rows],
            "geometry": [shapely.Point(r.get("lon", -8.4), r.get("lat", 41.55)).wkb for r in rows],
            "confidence": [r.get("conf", 0.8) for r in rows],
            "websites": [["https://e.invalid"]] * len(rows), "phones": [["+1"]] * len(rows), "addresses": [[{"freeform": "x"}]] * len(rows),
            "names": [{"primary": r.get("name", "Loja")} for r in rows],
            "sources": [src(r.get("ds", "zzds"), "rec-" + r["id"]) for r in rows],
            "operating_status": [r.get("status", "open") for r in rows],
            "taxonomy": [{"primary": h[-1], "hierarchy": h} for h in (r.get("hier", ["food_and_drink", "restaurant"]) for r in rows)],
        })

    def folder(self, rows):
        d = tempfile.TemporaryDirectory()
        self.addCleanup(d.cleanup)
        pq.write_table(self.table(rows), os.path.join(d.name, "place.parquet"))
        Path(d.name, "place.parquet.state").write_text('{"last_release": "2026-11-18.0"}', encoding="utf-8")
        return d.name

    ROWS = [
        {"id": "p-eat", "name": "Tasca do Mar"},
        {"id": "p-low", "name": "Baixa Confianca", "conf": 0.69},
        {"id": "p-nature", "name": "Miradouro Alto", "conf": 0.5, "hier": ["geographic_entities", "land_feature", "beach"]},
        {"id": "p-nature-low", "name": "Miradouro Baixo", "conf": 0.49, "hier": ["geographic_entities", "land_feature", "beach"]},
        {"id": "p-closed", "name": "Fechado", "status": "permanently_closed"},
        {"id": "p-temp", "name": "Pausa", "status": "temporarily_closed"},
        {"id": "p-weird", "name": "Estranho", "status": "inventado"},
        {"id": "p-nostatus", "name": "Sem Estado", "status": None},
        {"id": "p-priv1", "name": "Casa Um", "hier": ["lodging", "private_lodging", "holiday_rental_home"]},
        {"id": "p-priv2", "name": "Casa Dois", "hier": ["lodging", "private_lodging", "guest_house"]},
        {"id": "p-cottage", "name": "Cottage Tres", "hier": ["lodging", "cottage"]},
        {"id": "p-hotel", "name": "Hotel Central", "hier": ["lodging", "hotel"]},
        {"id": "p-out", "name": "Longe", "lon": -9.14, "lat": 38.72},
        {"id": "p-unknown", "name": "Sem Categoria", "hier": ["nothing_known"]},
        {"id": "p-noname", "name": "  "},
    ]

    def test_filters_and_counts(self):
        self.assertIsNotNone(CMAP)
        lines, report = b.build(self.folder(self.ROWS), CMAP)
        got = {json.loads(line)["source_record_id"] for line in lines}
        self.assertEqual(got, {"p-eat", "p-nature", "p-hotel", "p-nostatus"})
        c = report["counts"]
        self.assertEqual((c["rows"], c["written"], c["written_status_absent_as_open"]), (len(self.ROWS), 4, 1))
        self.assertEqual(c["left_out:private_lodging"], 2)
        self.assertEqual((c["left_out:permanently_closed"], c["left_out:temporarily_closed"], c["left_out:unknown_status"]), (1, 1, 1))
        self.assertEqual((c["left_out:low_confidence"], c["left_out:outside_box"], c["left_out:no_name"]), (2, 1, 1))
        self.assertEqual(c["left_out:category_not_importable"], 2)  # the unlisted stay and the unmapped label
        self.assertEqual({k: v for k, v in c.items() if k.startswith("written:")}, {"written:eat": 2, "written:nature": 1, "written:stay": 1})

    def test_the_output_has_exactly_the_importer_keys_and_no_contact_data(self):
        lines, _ = b.build(self.folder(self.ROWS), CMAP)
        for line in lines:
            rec = json.loads(line)
            self.assertEqual(list(rec), list(b.OUT_KEYS))
            self.assertEqual(rec["operating_status"], "open")
            self.assertEqual(rec["source_key"], rec["sources"][0]["dataset"])
            self.assertEqual(set(rec["sources"][0]), {"dataset", "id", "license"})
            self.assertNotIn("e.invalid", line)
            self.assertNotIn("agg", line)  # the aggregator's own confidence entry has no record id

    def test_the_same_input_gives_the_same_bytes_in_any_row_order(self):
        first, _ = b.build(self.folder(self.ROWS), CMAP)
        second, _ = b.build(self.folder(list(reversed(self.ROWS))), CMAP)
        self.assertEqual(first, second)
        self.assertEqual(first, sorted(first, key=lambda line: json.loads(line)["source_record_id"]))

    def test_too_many_invalid_values_stop_the_run_before_any_output(self):
        rows = [{"id": f"p{i}", "name": f"Loja {i}", "lon": -8.4 + i * 0.001} for i in range(100)]
        rows[0]["id"] = "bad id"
        rows[1]["id"] = "bad id 2"  # 2% of the candidates
        lines, report = b.build(self.folder(rows), CMAP)
        self.assertIsNone(lines)
        self.assertTrue(report["stopped"])
        self.assertEqual(dict(report["invalid"]), {("place_id", "chars:U+0020"): 2, ("source_id", "chars:U+0020"): 2})
        rows[1]["id"] = "fine"  # 1% exactly is accepted
        lines, _ = b.build(self.folder(rows), CMAP)
        self.assertEqual(len(lines), 99)

    def test_main_stops_with_exit_3_writes_nothing_and_removes_the_file_of_an_earlier_run(self):
        import contextlib
        import io

        rows = [{"id": f"p{i}", "name": f"Loja {i}", "lon": -8.4 + i * 0.001} for i in range(100)]
        rows[0]["id"], rows[1]["id"] = "bad id", "bad id 2"
        d = self.folder(rows)
        out, merges = os.path.join(d, "out.ndjson"), os.path.join(d, "merges.txt")
        Path(out).write_text("old\n", encoding="utf-8")
        Path(merges).write_text("old\n", encoding="utf-8")
        buf = io.StringIO()
        with contextlib.redirect_stdout(buf):
            code = b.main(["--data", d, "--category-map", str(CATEGORY_MAP), "--out", out, "--merges-out", merges])
        self.assertEqual(code, 3)
        self.assertFalse(os.path.exists(out) or os.path.exists(merges))
        self.assertIn("STOPPED", buf.getvalue())
        self.assertNotIn("bad id", buf.getvalue())

    def test_duplicates_are_joined_inside_build(self):
        rows = [{"id": "a", "name": "Tasca Nova", "conf": 0.9}, {"id": "b", "name": "Tasca Nova", "lon": -8.4 + 0.0001}]
        lines, report = b.build(self.folder(rows), CMAP)
        self.assertEqual([json.loads(line)["source_record_id"] for line in lines], ["a"])
        self.assertEqual(report["counts"]["merged:exact"], 1)

    def test_main_writes_a_file_and_prints_only_counts(self):
        import contextlib
        import io

        d = self.folder(self.ROWS)
        out = os.path.join(d, "out.ndjson")
        buf = io.StringIO()
        with contextlib.redirect_stdout(buf):
            self.assertEqual(b.main(["--data", d, "--category-map", str(CATEGORY_MAP), "--out", out]), 0)
        text = buf.getvalue()
        for secret in ("Tasca", "Hotel", "zzds", "rec-p-eat", "p-eat", "-8.4", "41.55"):
            self.assertNotIn(secret, text)
        self.assertIn("release 2026-11-18.0", text)
        self.assertEqual(len(Path(out).read_text(encoding="utf-8").splitlines()), 4)
        again = os.path.join(d, "out2.ndjson")
        with contextlib.redirect_stdout(io.StringIO()):
            b.main(["--data", d, "--category-map", str(CATEGORY_MAP), "--out", again])
        self.assertEqual(Path(out).read_bytes(), Path(again).read_bytes())


if __name__ == "__main__":
    unittest.main()
