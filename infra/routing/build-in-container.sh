#!/usr/bin/env bash
# Runs INSIDE the pinned Valhalla image, started by build-tiles.ps1: no network, non-root, read-only
# root filesystem. Mounts: /in (the extract and its .sha256, read-only), /tiles (the volume),
# /export/valhalla.json (the generated config, copied out so it can be reviewed in git).
# Usage: build-in-container.sh <extract file name> <threads>
set -euo pipefail

PBF_NAME=${1:?extract file name}
THREADS=${2:?threads}
IN=/in
OUT=/tiles
CFG=$OUT/valhalla.json
# Braga city centre, rounded to 4 decimals like the API will (ADR 0009).
LAT=41.5503
LON=-8.4270

# Runs one command and prints its wall time and the peak RSS of its biggest process.
stage() {
  python3 - "$@" <<'PY'
import resource, subprocess, sys, time
name, cmd = sys.argv[1], sys.argv[2:]
start = time.monotonic()
rc = subprocess.run(cmd, stdin=subprocess.DEVNULL).returncode
secs = time.monotonic() - start
rss = resource.getrusage(resource.RUSAGE_CHILDREN).ru_maxrss / 1024
print(f"STAGE {name}: exit={rc} seconds={secs:.0f} peak_rss_mib={rss:.0f}", flush=True)
sys.exit(rc)
PY
}

echo "== 1/6 checksum"
# The expected hash comes from the person who pinned it (PBF_SHA256, set by build-tiles.ps1 from sources.local), and is
# compared with the file this container will read, not with a hash computed from that same file earlier.
expected=${PBF_SHA256:?PBF_SHA256 is not set}
actual=$(sha256sum "$IN/$PBF_NAME" | cut -d' ' -f1)
[ "$expected" = "$actual" ] || { echo "SHA-256 mismatch: expected '$expected', got '$actual'"; exit 1; }
echo "sha256 OK: $actual"

echo "== 2/6 clean the volume (a previous build is replaced)"
# Second guard, in case the volume name check in build-tiles.ps1 is bypassed: never wipe a volume that holds
# something else. A volume from an earlier build always has valhalla.json (written in step 3, before the tiles).
if [ -n "$(ls -A "$OUT")" ] && [ ! -e "$OUT/tiles.tar" ] && [ ! -e "$OUT/valhalla.json" ]; then
  echo "Refusing to empty $OUT: it has files, but it is not a Valhalla tiles volume."
  exit 1
fi
find "$OUT" -mindepth 1 -delete

echo "== 3/6 config"
valhalla_build_config \
  --mjolnir-tile-dir "$OUT/tiles" --mjolnir-tile-extract "$OUT/tiles.tar" \
  --mjolnir-admin "$OUT/admin.sqlite" --mjolnir-timezone "" --mjolnir-traffic-extract "" \
  --mjolnir-landmarks "" --mjolnir-transit-dir "" --mjolnir-transit-feeds-dir "" \
  --mjolnir-concurrency "$THREADS" --additional-data-elevation "" > "$CFG"
python3 - "$CFG" <<'PY'
import json, sys
path = sys.argv[1]
cfg = json.load(open(path))
# "locate" is how the API detects "no road nearby" (distance to the nearest road, ADR 0009).
cfg["loki"]["actions"] = ["isochrone", "locate", "status"]
cfg["service_limits"]["isochrone"]["max_contours"] = 3
cfg["service_limits"]["isochrone"]["max_time_contour"] = 60
# max_distance (isochrone) is left at the default: measured, it does not block 60 min by car (ADR 0009).
# By default Valhalla snaps a point to the nearest road up to 35 km away and answers as if it were there. Keep the
# search to 1 km: more than the API accepts (500 m by car, 200 m on foot, issue #79), so a point farther than that
# finds no road, and the search for it is cheap. If you raise the API limits, raise this one first.
cfg["loki"]["service_defaults"]["search_cutoff"] = 1000
# The API only asks for time contours: refuse distance contours (the default allows up to 200 km).
cfg["service_limits"]["isochrone"]["max_distance_contour"] = 0
json.dump(cfg, open(path, "w"), indent=2)
PY

echo "== 4/6 admin database and tiles"
stage build_admins valhalla_build_admins -c "$CFG" "$IN/$PBF_NAME"
stage build_tiles valhalla_build_tiles -c "$CFG" "$IN/$PBF_NAME"

echo "== 5/6 tar extract (what the service reads)"
stage build_extract valhalla_build_extract -c "$CFG" -v
test -s "$OUT/tiles.tar"
rm -rf "$OUT/tiles" # the service reads the tar; the loose tiles would double the size
cp "$CFG" /export/valhalla.json

echo "== 6/6 check: 15, 30 and 60 min by car from Braga"
valhalla_service "$CFG" 2 > /tmp/service.log 2>&1 &
SERVICE=$!
trap 'kill $SERVICE 2>/dev/null || true' EXIT
for _ in $(seq 1 60); do
  curl -fsS -m 2 http://127.0.0.1:8002/status > /dev/null 2>&1 && break
  sleep 1
done
python3 - "$LAT" "$LON" <<'PY'
import json, sys, time, urllib.request

lat, lon = float(sys.argv[1]), float(sys.argv[2])
body = json.dumps({
    "locations": [{"lat": lat, "lon": lon}], "costing": "auto",
    "contours": [{"time": 15}, {"time": 30}, {"time": 60}], "polygons": True, "generalize": 100,
}).encode()

def ask():
    req = urllib.request.Request("http://127.0.0.1:8002/isochrone", body, {"Content-Type": "application/json"})
    start = time.monotonic()
    with urllib.request.urlopen(req, timeout=60) as r:
        raw = r.read()
    return time.monotonic() - start, raw

def bbox(geometry):
    rings = geometry["coordinates"] if geometry["type"] == "Polygon" else [r for p in geometry["coordinates"] for r in p]
    pts = [pt for ring in rings for pt in ring]
    xs, ys = [p[0] for p in pts], [p[1] for p in pts]
    return min(xs), min(ys), max(xs), max(ys)

first, raw = ask()
second, _ = ask()
fc = json.loads(raw)
boxes = {int(f["properties"]["contour"]): bbox(f["geometry"]) for f in fc["features"]}
print(f"ISOCHRONE 60 min car: first={first:.2f}s second={second:.2f}s bytes={len(raw)} contours={sorted(boxes)}")
for m, (x0, y0, x1, y1) in sorted(boxes.items()):
    print(f"  {m} min: lon span {x1 - x0:.2f} deg, lat span {y1 - y0:.2f} deg")
assert sorted(boxes) == [15, 30, 60], "expected exactly the 15, 30 and 60 minute contours"
x0, y0, x1, y1 = boxes[60]
assert x1 - x0 >= 0.4 and y1 - y0 >= 0.3, "the 60 minute area is too small: the tiles look wrong"
a = boxes[15]
assert a[0] >= x0 and a[1] >= y0 and a[2] <= x1 and a[3] <= y1, "the 15 minute area is not inside the 60 minute one"
print("CHECK OK")
PY

echo "== numbers"
echo "service peak RSS (MiB): $(awk '/VmHWM/ {printf "%d", $2/1024}' /proc/$SERVICE/status)"
echo "container peak memory incl. file cache (MiB): $(( $(cat /sys/fs/cgroup/memory.peak) / 1048576 ))"
du -sk "$OUT"/* | awk '{printf "volume %s: %.0f MiB\n", $2, $1/1024}'
