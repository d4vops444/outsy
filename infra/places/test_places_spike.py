"""Tests of places_spike.py. The pure logic needs only the standard library; the two tests that build a tiny Parquet file
need pyarrow and shapely (they are skipped without them), so run all of it with the venv python of the README.
  python -B -m unittest discover -s infra/places"""
import json
import os
import tempfile
import time
import unittest

import places_spike as p

try:
    import pyarrow as pa
    import pyarrow.parquet as pq
    import shapely
except ImportError:  # the bare image has none of them
    pa = None


class CategoryTests(unittest.TestCase):
    def test_specific_label_wins_over_broad_one(self):
        self.assertEqual(p.category_of(["food_and_drink", "casual_eatery", "cafe"]), "cafe")
        self.assertEqual(p.category_of(["food_and_drink", "restaurant", "european_restaurant"]), "eat")
        self.assertEqual(p.category_of(["sports_and_recreation", "park", "playground"]), "other")
        self.assertEqual(p.category_of(["sports_and_recreation", "park", "national_park"]), "nature")
        self.assertEqual(p.category_of(["geographic_entities", "built_feature", "bridge"]), "other")
        self.assertEqual(p.category_of(["geographic_entities", "land_feature", "beach"]), "nature")
        self.assertEqual(p.category_of(["lodging", "hotel"]), "stay")

    def test_bakery_bars_gym_spa_moved(self):
        self.assertEqual(p.category_of(["food_and_drink", "casual_eatery", "bakery"]), "cafe")
        for path in (["food_and_drink", "alcoholic_beverage_venue", "bar"],
                     ["food_and_drink", "alcoholic_beverage_venue", "bar", "pub"],
                     ["food_and_drink", "alcoholic_beverage_venue", "bar", "cocktail_bar"],
                     ["food_and_drink", "alcoholic_beverage_venue", "lounge"],
                     ["food_and_drink", "alcoholic_beverage_venue", "beer_garden"]):
            self.assertEqual(p.category_of(path), "cafe", path)
        # more specific labels keep winning over the bar branch, and tapas bars stay restaurants
        self.assertEqual(p.category_of(["food_and_drink", "alcoholic_beverage_venue", "winery"]), "do")
        self.assertEqual(p.category_of(["food_and_drink", "alcoholic_beverage_venue", "brewery"]), "do")
        self.assertEqual(p.category_of(["food_and_drink", "casual_eatery", "tapas_bar"]), "eat")
        self.assertEqual(p.category_of(["sports_and_recreation", "sport_or_fitness_facility", "gym"]), "do")
        self.assertEqual(p.category_of(["lifestyle_services", "wellness_service", "spa"]), "do")
        self.assertEqual(p.category_of(["lifestyle_services", "wellness_service", "spa", "day_spa"]), "do")

    def test_unknown_or_missing(self):
        self.assertEqual(p.category_of(["shopping", "fashion_and_apparel_store"]), "other")
        self.assertEqual(p.category_of([]), "other")
        self.assertEqual(p.category_of(None), "other")

    def test_every_mapped_value_is_a_known_category(self):
        self.assertLessEqual(set(p.CATEGORY_MAP.values()), set(p.ORDER))


class PrivateLodgingTests(unittest.TestCase):
    def test_exact_label_on_the_path(self):
        f = p.private_lodging_label
        self.assertEqual(f(["lodging", "private_lodging", "holiday_rental_home"], "holiday_rental_home"), "holiday_rental_home")
        self.assertEqual(f(["lodging", "private_lodging", "guest_house"], "guest_house"), "private_lodging")  # found through the path
        self.assertEqual(f(["lodging", "hotel"], "hotel"), None)
        self.assertEqual(f(["lodging", "hostel"], "hostel"), None)
        self.assertEqual(f([], None), None)
        self.assertEqual(f(["lodging", "private_lodging_x"], "private_lodging_x"), None)  # exact match, not a prefix


class ValidationTests(unittest.TestCase):
    def test_release_format(self):
        self.assertEqual(p.check_release("2026-11-18.0"), "2026-11-18.0")
        for bad in ("2026-11-18.0`|x", "2026-11-18", "x2026-11-18.0", "2026-11-18.0\n", "![x](https://e.invalid/a.png)", "", None):
            with self.assertRaises(SystemExit) as cm:
                p.check_release(bad)
            self.assertNotIn("18", str(cm.exception))  # the value is never echoed

    def test_labels_format(self):
        p.check_labels(["food_and_drink", "cafe"], "cafe")
        p.check_labels([], None)
        for bad in (["a|b"], ["ok", "A"], ["`x`"], ["a\nb"], [""], ["x y"]):
            with self.assertRaises(SystemExit):
                p.check_labels(bad, None)
        with self.assertRaises(SystemExit):
            p.check_labels(["ok"], "a|b")

    def test_md_text_cleans_markdown_and_control_characters(self):
        self.assertEqual(p.md_text("A | B `c` [d](e) <f> \\ \x1b[31m  x\ny"), "A B c d (e) f 31m x y")
        self.assertNotIn("![", p.md_text("![x](https://e.invalid/a.png)"))
        self.assertEqual(p.md_text(None), "")

    def test_bad_release_stops_before_any_file_is_written(self):
        with tempfile.TemporaryDirectory() as data, tempfile.TemporaryDirectory() as out:
            with open(f"{data}/place.parquet.state", "w", encoding="utf-8") as f:
                json.dump({"last_release": "2026-11-18.0`|x"}, f)
            with self.assertRaises(SystemExit):
                p.main(["--data", data, "--out", out])
            self.assertEqual(os.listdir(out), [])


class ConfidenceTests(unittest.TestCase):
    def test_buckets_are_cumulative_and_inclusive(self):
        self.assertEqual(p.conf_flags(0.49), (False, False, False))
        self.assertEqual(p.conf_flags(0.5), (True, False, False))
        self.assertEqual(p.conf_flags(0.7), (True, True, False))
        self.assertEqual(p.conf_flags(0.9), (True, True, True))
        self.assertEqual(p.conf_flags(None), (False, False, False))


class DuplicateTests(unittest.TestCase):
    LAT = 41.55
    DEG_25M = 25 / p.M_PER_DEG

    def roots(self, names, dlat):
        n = [p.norm_name(x) for x in names]
        return p.duplicate_roots(n, [-8.43] * len(n), [self.LAT + d for d in dlat])[0]

    def test_norm_name(self):
        self.assertEqual(p.norm_name("Pingo-Doce"), p.norm_name("  PINGO doce "))
        self.assertEqual(p.norm_name("Café Brasileira"), p.norm_name("Cafe  Brasileira"))
        self.assertEqual(p.norm_name(None), "")

    def test_name_words_are_whole_words(self):
        self.assertEqual(p.name_words("Miradouro de São Mário"), {"miradouro", "de", "sao", "mario"})
        self.assertNotIn("rio", p.name_words("Mário"))

    def test_close_same_name_is_duplicate_far_is_not(self):
        r = self.roots(["Café A", "cafe a", "Café A"], [0, 0.9 * self.DEG_25M, 1.2 * self.DEG_25M])
        self.assertEqual(r[0], r[1])  # 22 m
        self.assertEqual(r[1], r[2])  # chain: the third is 5 m from the second
        r = self.roots(["Café A", "Café A"], [0, 1.2 * self.DEG_25M])
        self.assertNotEqual(r[0], r[1])  # 30 m

    def test_different_name_or_empty_name_is_not_duplicate(self):
        r = self.roots(["Café A", "Café B", "", ""], [0, 0, 0, 0])
        self.assertEqual(len(set(r)), 4)

    def test_pairs_across_a_cell_border_are_found_in_both_directions(self):
        # walk a pair of points 20 m apart across many cell borders (the cell is 25 m wide): every pair must be linked
        for k in range(60):
            base = k * 0.37 * self.DEG_25M
            for a, b in ((base, base + 0.8 * self.DEG_25M), (base + 0.8 * self.DEG_25M, base)):
                r = self.roots(["Café A", "Café A"], [a, b])
                self.assertEqual(r[0], r[1], (k, a, b))
        r = self.roots(["Café A", "Café A"], [0, 1.04 * self.DEG_25M])  # 26 m, in neighbouring cells: not linked
        self.assertNotEqual(r[0], r[1])

    def test_big_group_is_not_quadratic(self):
        # 20 000 records with the same name, 100 m apart on a grid: nothing to link, must finish in a moment
        step = 100 / p.M_PER_DEG
        lons = [-8.7 + (i % 200) * step for i in range(20000)]
        lats = [41.3 + (i // 200) * step for i in range(20000)]
        t0 = time.monotonic()
        roots, capped = p.duplicate_roots(["pingodoce"] * 20000, lons, lats)
        self.assertLess(time.monotonic() - t0, 10)
        self.assertEqual((len(set(roots)), capped), (20000, 0))

    def test_dense_neighbourhood_is_cut_and_counted(self):
        # 3000 records of the same name on the same spot: with a cap of 100 neighbours the cut is reported and it ends fast
        t0 = time.monotonic()
        roots, capped = p.duplicate_roots(["x1"] * 3000, [-8.43] * 3000, [41.55] * 3000, max_near=100)
        self.assertLess(time.monotonic() - t0, 10)
        self.assertGreaterEqual(capped, 1)
        self.assertLess(len(set(roots)), 3000)  # what could be compared was linked


class AnonymiserTests(unittest.TestCase):
    def test_letters_follow_counts_then_name(self):
        self.assertEqual(p.assign_letters({"zeta": 5, "alpha": 9, "beta": 5}), {"alpha": "A", "beta": "B", "zeta": "C"})

    def test_letters_go_past_z(self):
        self.assertEqual([p.letter(i) for i in (0, 25, 26, 27, 701, 702)], ["A", "Z", "AA", "AB", "ZZ", "AAA"])

    def test_leak_guard_matches_whole_words_only(self):
        self.assertEqual(p.leaks("source A comes from Acme; zedx", {"acme", "zed"}), ["acme"])
        self.assertEqual(p.leaks("sources A and B", {"acme", "zed"}), [])

    def render_pair(self, name="Zzyzx Grill"):
        base = {"cat": "eat", "label": "restaurant", "hier": [], "conf": 0.8, "status": None, "addr": True, "web": False, "phone": True,
                "lic": {"secretco": {"CC0"}}, "lon": -8.4, "lat": 41.5, "dup": False, "dup_extra": False}
        recs = [dict(base, name=name, words=set(), ds=frozenset({"secretco"})),
                dict(base, name="Other", words={"other"}, ds=frozenset({"secretco"}))]
        info = {"excluded": p.Counter(stay=3), "excluded_labels": p.Counter(holiday_rental_home=3), "capped": 0, "include_private": False}
        letters = p.assign_letters({"secretco": 2})
        pub = p.render(recs, "2000-01-01.0", lambda d: letters[d], {}, info)
        loc = p.render(recs, "2000-01-01.0", lambda d: f"{letters[d]} = {p.md_text(d)}", {}, info, local=True)
        return pub, loc

    def test_public_report_has_no_dataset_name_and_no_sample(self):
        pub, loc = self.render_pair()
        self.assertEqual(p.leaks(pub, {"secretco", "Zzyzx"}), [])
        self.assertIn("secretco", loc)
        self.assertIn("Zzyzx Grill", loc)

    def test_both_reports_show_the_excluded_counts(self):
        pub, loc = self.render_pair()
        for text in (pub, loc):
            self.assertIn("EXCLUDED by default", text)
            self.assertIn("3 records left out", text)
            self.assertIn("stay 3", text)
            self.assertIn("holiday_rental_home 3", text)

    def test_hostile_name_cannot_make_a_link_or_image_or_break_the_fence(self):
        _, loc = self.render_pair("![x](https://e.invalid/a.png) ``` | evil")
        samples = loc.split("## 7.")[1]
        self.assertNotIn("![", samples)
        self.assertNotIn("](", samples)
        self.assertEqual(samples.count("```"), 2 * len(p.ORDER))  # only our own fences


class CheckModeTests(unittest.TestCase):
    def make(self, files):
        d = tempfile.TemporaryDirectory()
        self.addCleanup(d.cleanup)
        for name, text in files.items():
            with open(os.path.join(d.name, name), "wb") as f:
                f.write(text if isinstance(text, bytes) else text.encode())
        return d.name

    def test_finds_words_in_any_versioned_file_and_skips_local_files(self):
        root = self.make({"README.md": "clean text", "a.py": "# comes from Acme Corp", "report.local.md": "Acme", "secrets.local": "acme"})
        bad, seen = p.find_leaky_files(root, ["acme"])
        self.assertEqual([os.path.basename(b) for b in bad], ["a.py"])
        self.assertEqual(seen, 2)
        self.assertEqual(p.find_leaky_files(root, ["acmex"])[0], [])  # whole words only

    def test_unreadable_file_fails_closed(self):
        root = self.make({"x.bin": b"\xff\xfe\x00\x80"})
        self.assertEqual(len(p.find_leaky_files(root, ["acme"])[0]), 1)

    def test_check_names_exits_without_printing_the_word(self):
        root = self.make({"README.md": "mentions Acme here"})
        words = self.make({"w": "acme\n"})
        with self.assertRaises(SystemExit) as cm:
            p.main(["--check-names", os.path.join(words, "w"), "--root", root])
        self.assertIn("README.md", str(cm.exception))
        self.assertNotIn("acme", str(cm.exception).lower())

    def test_check_names_refuses_empty_word_list_or_empty_folder(self):
        root = self.make({"README.md": "x"})
        empty = self.make({"w": "\n"})
        with self.assertRaises(SystemExit):
            p.main(["--check-names", os.path.join(empty, "w"), "--root", root])
        words = self.make({"w": "acme\n"})
        with self.assertRaises(SystemExit):
            p.main(["--check-names", os.path.join(words, "w"), "--root", self.make({})])

    def test_check_names_passes_when_clean(self):
        root = self.make({"README.md": "clean"})
        words = self.make({"w": "acme\n"})
        p.main(["--check-names", os.path.join(words, "w"), "--root", root])


@unittest.skipIf(pa is None, "needs pyarrow and shapely (use the venv python)")
class LoadPlacesTests(unittest.TestCase):
    def table(self, rows):
        def src(ds):
            return [{"dataset": ds, "provider": ds, "resource": ds, "license": "CC0", "record_id": "1"}]

        return pa.table({
            "geometry": [shapely.Point(-8.4 + k * 0.01, 41.5).wkb for k in range(len(rows))],
            "confidence": [0.8] * len(rows), "websites": [["https://e.invalid"]] * len(rows), "phones": [["+1"]] * len(rows),
            "addresses": [[{"freeform": "x"}]] * len(rows), "names": [{"primary": f"N{k}"} for k in range(len(rows))],
            "sources": [src("zzds")] * len(rows), "operating_status": ["open"] * len(rows),
            "taxonomy": [{"primary": h[-1], "hierarchy": h} for h in rows],
        })

    def write(self, rows):
        d = tempfile.TemporaryDirectory()
        self.addCleanup(d.cleanup)
        path = os.path.join(d.name, "place.parquet")
        pq.write_table(self.table(rows), path)
        return path

    ROWS = [["food_and_drink", "restaurant"], ["lodging", "private_lodging", "holiday_rental_home"], ["lodging", "hotel"],
            ["lodging", "private_lodging", "guest_house"]]

    def test_private_lodging_is_left_out_by_default_and_counted(self):
        recs, secrets, info = p.load_places(self.write(self.ROWS))
        self.assertEqual([r["cat"] for r in recs], ["eat", "stay"])
        self.assertEqual(dict(info["excluded"]), {"stay": 2})
        self.assertEqual(dict(info["excluded_labels"]), {"holiday_rental_home": 1, "private_lodging": 1})
        self.assertEqual(secrets, {"zzds"})  # words are collected from the excluded records too

    def test_flag_keeps_them(self):
        recs, _, info = p.load_places(self.write(self.ROWS), include_private=True)
        self.assertEqual(len(recs), 4)
        self.assertEqual(sum(info["excluded"].values()), 0)

    def test_bad_label_in_the_data_stops_the_run(self):
        with self.assertRaises(SystemExit):
            p.load_places(self.write([["food_and_drink", "bad|label"]]))


class SummaryTests(unittest.TestCase):
    def test_counts(self):
        def mk(**k):
            return dict({"addr": False, "web": False, "phone": False, "conf": None, "status": None, "dup": False, "dup_extra": False}, **k)

        s = p.summarise([mk(conf=0.95, addr=True), mk(conf=0.6, status="permanently_closed"), mk(status="temporarily_closed")])
        self.assertEqual((s["n"], s["addr"], s["c50"], s["c70"], s["c90"], s["conf_none"]), (3, 1, 2, 1, 1, 1))
        self.assertEqual((s["perm"], s["temp"], s["net50"], s["perm_c70"]), (1, 1, 1, 0))


if __name__ == "__main__":
    unittest.main()
