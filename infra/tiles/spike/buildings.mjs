// Spike: how many buildings in the local basemap (z15) carry a height?
// Reads the local basemap (read-only), writes one SVG to /out. Needs no network: run it with
// --network none. Run in Docker, see infra/tiles/README.md ("Building heights spike").
import fs from "node:fs";
import zlib from "node:zlib";
import { PMTiles } from "pmtiles";
import { VectorTile } from "@mapbox/vector-tile";
import { PbfReader } from "pbf";

const FILE = process.env.TILES_FILE ?? "/data/basemap.pmtiles";
const MAX_READ = 16 * 2 ** 20; // a tile or directory read is never bigger than this
const MAX_TILE = 8 * 2 ** 20; // nor a tile once gunzipped
const EXPORT_DIR = process.env.EXPORT_DIR; // optional: also write the pieces for the Overture comparison (see overture-compare.py)
const exported = { pieces: [] };
const OUT = process.env.OUT_SVG ?? "/out/braga-se-z15.svg";
const Z = 15;
const BOX = [-8.79, 41.28, -8.07, 41.80]; // minLon,minLat,maxLon,maxLat (the extract)
const SE = [-8.427, 41.5503]; // Se de Braga (lon, lat): centre of the picture
const ZONE = [SE[0] - 0.0091, SE[1] - 0.0068, SE[0] + 0.0091, SE[1] + 0.0068]; // about 1.5 km square
const PUBLIC = new Set(["townhall", "school", "university", "college", "library", "museum", "hospital", "clinic",
  "police", "fire_station", "post_office", "place_of_worship", "kindergarten", "theatre", "arts_centre",
  "courthouse", "stadium", "sports_centre", "nursing_home", "monastery", "convent", "archive", "marketplace"]);

const fd = fs.openSync(FILE, "r");
const source = {
  getKey: () => FILE,
  getBytes: async (offset, length) => {
    if (!(length > 0 && length <= MAX_READ)) throw new Error(`refusing to read ${length} bytes`);
    const b = Buffer.alloc(length);
    const n = fs.readSync(fd, b, 0, length, offset);
    if (n !== length) throw new Error("short read: the tiles file is truncated");
    return { data: b.buffer.slice(b.byteOffset, b.byteOffset + length) };
  },
};
const pm = new PMTiles(source);

const tx = (lon) => Math.floor(((lon + 180) / 360) * 2 ** Z);
const ty = (lat) => {
  const r = (lat * Math.PI) / 180;
  return Math.floor(((1 - Math.log(Math.tan(r) + 1 / Math.cos(r)) / Math.PI) / 2) * 2 ** Z);
};
const inBox = (lon, lat, b) => lon >= b[0] && lon <= b[2] && lat >= b[1] && lat <= b[3];
const pip = (pt, rings) => {
  let c = false;
  for (const r of rings)
    for (let i = 0, j = r.length - 1; i < r.length; j = i++) {
      const a = r[i], b = r[j];
      if (a[1] > pt[1] !== b[1] > pt[1] && pt[0] < ((b[0] - a[0]) * (pt[1] - a[1])) / (b[1] - a[1]) + a[0]) c = !c;
    }
  return c;
};
const polysOf = (g) => (g.type === "Polygon" ? [g.coordinates] : g.type === "MultiPolygon" ? g.coordinates : []);
const q = (arr, p) => arr[Math.min(arr.length - 1, Math.floor(p * arr.length))];

// id+kind -> { kind, height, minHeight, bbox (union of the pieces), names }
const uniq = new Map();
const pois = new Map(); // id -> { name, kind, lon, lat }
let pieces = 0;
const drawn = []; // pieces inside the picture zone: { rings, hasHeight, part }
let tiles = 0;

for (let x = tx(BOX[0]); x <= tx(BOX[2]); x++) {
  for (let y = ty(BOX[3]); y <= ty(BOX[1]); y++) {
    const t = await pm.getZxy(Z, x, y);
    if (!t) continue;
    tiles++;
    let buf = Buffer.from(t.data);
    if (buf[0] === 0x1f && buf[1] === 0x8b) buf = zlib.gunzipSync(buf, { maxOutputLength: MAX_TILE });
    const vt = new VectorTile(new PbfReader(buf));
    const tilePois = [];
    const P = vt.layers.pois;
    if (P) {
      for (let i = 0; i < P.length; i++) {
        const f = P.feature(i);
        if (!f.properties.name) continue;
        const [lon, lat] = f.toGeoJSON(x, y, Z).geometry.coordinates;
        const p = { name: String(f.properties.name).replace(/[^\p{L}\p{N} .,'()/&-]/gu, "?"), kind: f.properties.kind, lon, lat };
        pois.set(`${f.id}`, p);
        tilePois.push([`${f.id}`, p]);
      }
    }
    const L = vt.layers.buildings;
    if (!L) continue;
    for (let i = 0; i < L.length; i++) {
      const f = L.feature(i);
      const kind = f.properties.kind;
      if (kind !== "building" && kind !== "building_part") continue; // skips "address" points
      if (f.id === undefined) throw new Error("building feature without an id: the per-id count would be wrong");
      pieces++;
      const polys = polysOf(f.toGeoJSON(x, y, Z).geometry);
      let x0 = 180, y0 = 90, x1 = -180, y1 = -90;
      for (const p of polys) for (const r of p) for (const [lon, lat] of r) {
        x0 = Math.min(x0, lon); x1 = Math.max(x1, lon); y0 = Math.min(y0, lat); y1 = Math.max(y1, lat);
      }
      const key = `${kind}:${f.id}`;
      let u = uniq.get(key);
      if (!u) {
        u = { id: `${f.id}`, kind, height: f.properties.height, minHeight: f.properties.min_height, bbox: [x0, y0, x1, y1], names: new Set() };
        uniq.set(key, u);
      } else {
        u.bbox = [Math.min(u.bbox[0], x0), Math.min(u.bbox[1], y0), Math.max(u.bbox[2], x1), Math.max(u.bbox[3], y1)];
      }
      if (EXPORT_DIR) for (const poly of polys) exported.pieces.push(JSON.stringify({ i: `${f.id}`, k: kind, h: f.properties.height ?? null, m: f.properties.min_height ?? null, g: poly.map((r) => r.map(([lo, la]) => [+lo.toFixed(6), +la.toFixed(6)])) }));
      for (const [pid, p] of tilePois) for (const poly of polys) if (pip([p.lon, p.lat], poly)) u.names.add(pid);
      if (x1 >= ZONE[0] && x0 <= ZONE[2] && y1 >= ZONE[1] && y0 <= ZONE[3])
        for (const poly of polys) drawn.push({ rings: poly, hasHeight: f.properties.height !== undefined, part: kind === "building_part" });
    }
  }
}

fs.closeSync(fd);

// --- 1. Percentages over the whole box (unique ids whose centre is inside the box). The centre is the middle of the
// bounding box of the union of a feature's pieces (not a centroid). ---
const inside = [...uniq.values()].filter((u) => inBox((u.bbox[0] + u.bbox[2]) / 2, (u.bbox[1] + u.bbox[3]) / 2, BOX));
console.log(`tiles read: ${tiles}; building/building_part pieces: ${pieces}; unique ids: ${uniq.size}; unique inside box: ${inside.length}`);
console.log(`duplication from tile splits: ${pieces - uniq.size} extra pieces (${(((pieces - uniq.size) / uniq.size) * 100).toFixed(1)}% of unique); counts below are per unique feature id`);
const pct = (a, b) => (b ? ((a / b) * 100).toFixed(1) + "%" : "n/a");
for (const kind of ["building", "building_part", "ALL"]) {
  const s = inside.filter((u) => kind === "ALL" || u.kind === kind);
  const h = s.filter((u) => u.height !== undefined), m = s.filter((u) => u.minHeight !== undefined);
  const none = s.filter((u) => u.height === undefined && u.minHeight === undefined);
  console.log(`[${kind}] n=${s.length} height=${h.length} (${pct(h.length, s.length)}) min_height=${m.length} (${pct(m.length, s.length)}) neither=${none.length} (${pct(none.length, s.length)})`);
}
for (const kind of ["building", "building_part", "ALL"]) {
  const hs = inside.filter((u) => (kind === "ALL" || u.kind === kind) && typeof u.height === "number").map((u) => u.height).sort((a, b) => a - b);
  if (!hs.length) continue;
  const freq = {};
  for (const v of hs) freq[v] = (freq[v] || 0) + 1;
  const top = Object.entries(freq).sort((a, b) => b[1] - a[1]).slice(0, 12).map(([v, c]) => `${v}:${c}`).join(" ");
  const mult3 = hs.filter((v) => Number.isInteger(v) && v % 3 === 0).length;
  console.log(`[${kind}] height min=${hs[0]} median=${q(hs, 0.5)} p90=${q(hs, 0.9)} max=${hs[hs.length - 1]}; <=0: ${hs.filter((v) => v <= 0).length}; >100: ${hs.filter((v) => v > 100).length}; non-integer: ${hs.filter((v) => !Number.isInteger(v)).length}; multiple of 3: ${mult3} (${pct(mult3, hs.length)})`);
  console.log(`[${kind}] most frequent heights (value:count): ${top}`);
}

// --- 2. Units: tallest buildings with a named place inside ---
const place = (u) => [...u.names].map((id) => `${pois.get(id).name} (${pois.get(id).kind})`).join("; ") || "(no named POI inside)";
const c3 = (u) => `${((u.bbox[1] + u.bbox[3]) / 2).toFixed(3)},${((u.bbox[0] + u.bbox[2]) / 2).toFixed(3)}`;
console.log("Units (sanity check, not proof). Tallest 12 'building' features (lat,lon; height; named POI inside):");
for (const u of inside.filter((u) => u.kind === "building" && typeof u.height === "number").sort((a, b) => b.height - a.height).slice(0, 12))
  console.log(`  ${c3(u)}  height=${u.height}  ${place(u)}`);
console.log("named buildings of interest near the Se (height; has name POI):");
for (const u of inside.filter((u) => u.names.size && inBox((u.bbox[0] + u.bbox[2]) / 2, (u.bbox[1] + u.bbox[3]) / 2, ZONE) && u.kind === "building"))
  for (const id of u.names) {
    const p = pois.get(id);
    if (/^(Sé|Sé Catedral.*|Torre.*|Igreja.*|Câmara.*|Biblioteca.*)$/i.test(p.name)) console.log(`  ${p.name} [${p.kind}] ${c3(u)} height=${u.height ?? "none"}`);
  }

// --- 3. Where heights are missing / present: public buildings (POI inside the footprint) ---
const rows = [];
for (const u of inside.filter((u) => u.kind === "building"))
  for (const id of u.names) {
    const p = pois.get(id);
    if (PUBLIC.has(p.kind)) rows.push({ name: p.name, kind: p.kind, lat: ((u.bbox[1] + u.bbox[3]) / 2).toFixed(3), lon: ((u.bbox[0] + u.bbox[2]) / 2).toFixed(3), h: u.height, z: inBox(p.lon, p.lat, ZONE) });
  }
const pick = (arr) => { const seen = new Set(); return arr.filter((r) => !seen.has(r.name) && seen.add(r.name)); };
const show = (label, arr) => {
  const s = pick([...arr.filter((r) => r.z), ...arr.filter((r) => !r.z)]).slice(0, 10);
  console.log(`${label} (${arr.length} public buildings in the box; showing ${s.length}, those near the Se first):`);
  for (const r of s) console.log(`  ${r.lat},${r.lon}  ${r.name} [${r.kind}]${r.h !== undefined ? " height=" + r.h : ""}`);
};
show("Public buildings WITHOUT height", rows.filter((r) => r.h === undefined));
show("Public buildings WITH height", rows.filter((r) => r.h !== undefined));

// --- 4. Picture: red = no height, green = has height (building_part drawn on top, thin outline) ---
const W = 900;
const sx = (lon) => (((lon - ZONE[0]) / (ZONE[2] - ZONE[0])) * W).toFixed(1);
const sy = (lat) => (((ZONE[3] - lat) / (ZONE[3] - ZONE[1])) * W).toFixed(1);
const path = (rings) => rings.map((r) => "M" + r.map(([lo, la]) => `${sx(lo)} ${sy(la)}`).join("L") + "Z").join("");
const svg = [`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${W} ${W + 40}" width="${W}" height="${W + 40}" font-family="sans-serif" font-size="14">`,
  `<rect width="${W}" height="${W + 40}" fill="#f4f1ea"/>`];
for (const d of [...drawn.filter((d) => !d.part), ...drawn.filter((d) => d.part)])
  svg.push(`<path d="${path(d.rings)}" fill="${d.hasHeight ? "#2e7d32" : "#d62d20"}" fill-opacity="${d.part ? 0.55 : 0.85}" stroke="${d.part ? "#111" : "none"}" stroke-width="0.4" fill-rule="evenodd"/>`);
svg.push(`<path d="M${sx(SE[0]) - 8} ${sy(SE[1])}h16M${sx(SE[0])} ${sy(SE[1]) - 8}v16" stroke="#111" stroke-width="2"/>`);
svg.push(`<text x="10" y="${W + 26}">Braga, z15 buildings, 1.5 km around the Se (+). Red: no height. Green: has height. Outlined: building_part.</text></svg>`);
fs.writeFileSync(OUT, svg.join("\n"));
const nr = drawn.filter((d) => !d.part && !d.hasHeight).length, ng = drawn.filter((d) => !d.part && d.hasHeight).length;
console.log(`picture: ${OUT}; pieces drawn: ${drawn.length} (buildings without height ${nr}, with height ${ng})`);

// --- 5. Optional export for the Overture comparison: pieces, named POIs, and (building, POI) pairs ---
if (EXPORT_DIR) {
  const w = (name, rows) => fs.writeFileSync(`${EXPORT_DIR}/${name}`, rows.join("\n") + "\n");
  const pairs = [];
  for (const u of inside) if (u.kind === "building") for (const id of u.names) pairs.push(JSON.stringify({ b: u.id, h: u.height ?? null, k: pois.get(id).kind, n: pois.get(id).name, x: pois.get(id).lon, y: pois.get(id).lat }));
  w("t1-pieces.ndjson", exported.pieces);
  w("t1-poi-pairs.ndjson", pairs);
  console.log(`exported ${exported.pieces.length} pieces and ${pairs.length} building-POI pairs to ${EXPORT_DIR}`);
}
