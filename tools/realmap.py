"""Lay out the map and Center City views from real map data.

Reads stations and lines from web/board.json and writes web/map.json and
web/center.json. Tracks
come from SEPTA's timetable files; water, parks, streets and counties come from the
US Census Bureau (public domain). Files are downloaded into the folder you
name, about 130 MB, and reused next time:

    python tools/realmap.py <download folder>
"""
import csv, io, json, math, os, re, struct, sys, urllib.request, zipfile
from collections import defaultdict

if len(sys.argv) != 2:
    sys.exit(__doc__)
folder = sys.argv[1]
TIGER = "https://www2.census.gov/geo/tiger/TIGER2024"
FILES = {"gtfs_public.zip": "https://github.com/septadev/GTFS/releases/latest/download/gtfs_public.zip",
         "roads.zip": TIGER + "/PRIMARYROADS/tl_2024_us_primaryroads.zip",
         "places.zip": "https://www2.census.gov/geo/docs/maps-data/data/gazetteer/2024_Gazetteer/2024_Gaz_place_national.zip"}
for county in "42101 42017 42091 42045 42029 42011 34007 34005 34015 34021 34033 34019 10003".split():
    FILES["water_%s.zip" % county] = TIGER + "/AREAWATER/tl_2024_%s_areawater.zip" % county
FILES["patco.zip"] = "https://rapid.nationalrtap.org/GTFSFileManagement/UserUploadFiles/13562/PATCO_GTFS.zip"
FILES["counties.zip"] = "https://www2.census.gov/geo/tiger/GENZ2023/shp/cb_2023_us_county_500k.zip"
for state in ("42", "34", "10", "24"):
    FILES["parks_%s.zip" % state] = TIGER + "/AREALM/tl_2024_%s_arealm.zip" % state
    FILES["main_%s.zip" % state] = TIGER + "/PRISECROADS/tl_2024_%s_prisecroads.zip" % state
for county in ("42101", "34007"):
    FILES["streets_%s.zip" % county] = TIGER + "/ROADS/tl_2024_%s_roads.zip" % county
os.makedirs(folder, exist_ok=True)
for name, url in FILES.items():
    f = os.path.join(folder, name)
    if not os.path.exists(f):
        print("downloading", name)
        urllib.request.urlretrieve(url, f + ".part")
        os.replace(f + ".part", f)

board = json.load(open("web/board.json", encoding="utf-8"))
st, lines = board["stations"], board["lines"]
gtfs = zipfile.ZipFile(os.path.join(folder, "gtfs_public.zip"))
W, H = 1920, 1080
LAT, LON = 39.9526, -75.1652


# End-of-line names: station, system, text, offset, anchor.
LABELS = [("Doylestown", "R", "Doylestown", 0, -14, "middle"), ("Warminster", "R", "Warminster", 12, -6, "start"),
          ("West Trenton", "R", "West Trenton", 12, -8, "start"), ("Trenton Transit Center", "R", "Trenton", 13, 8, "start"),
          ("Fox Chase", "R", "Fox Chase", 12, 0, "start"), ("Frankford Transit Center", "L", "Frankford", 4, -14, "middle"),
          ("Chestnut Hill East", "R", "Chestnut Hill", 0, -13, "middle"),
          ("Norristown Elm Street", "R", "Norristown", -4, -13, "end"), ("Cynwyd", "R", "Cynwyd", -2, -11, "end"),
          ("Thorndale", "R", "Thorndale", -12, 5, "end"), ("Wawa", "R", "Wawa", -12, 5, "end"),
          ("Airport Terminals E & F", "R", "Airport", 13, 10, "start"), ("69th St Transit Center", "L", "69th St", -11, -3, "end"),
          ("NRG Station", "B", "NRG Station", 13, 8, "start")]
BOX_LABELS = [[], [("Newark DE", "R", "Newark", 8, 20, "start")]]  # the same, for each box below
DELAWARE = {"Claymont Transit Center", "Wilmington", "Churchman's Crossing", "Newark DE"}


# The map is flat and true to scale, and fits the Pennsylvania stations to the height
# of the screen. The four in Delaware run off the bottom, and have a box of their own.
TOP, BOTTOM, MIDDLE = 44, 1024, 905
km = lambda lat, lon: ((lon - LON) * 111.32 * math.cos(math.radians(LAT)), -(lat - LAT) * 110.57)
_x, _y = zip(*(km(s["lat"], s["lon"]) for s in st if s["name"] not in DELAWARE))
ZOOM = (BOTTOM - TOP) / (max(_y) - min(_y))
CX, CY = MIDDLE - ZOOM * (max(_x) + min(_x)) / 2, TOP - ZOOM * min(_y)
print("%.1f pixels per km, City Hall at %.0f, %.0f" % (ZOOM, CX, CY))


def project(lat, lon):
    x, y = km(lat, lon)
    return CX + ZOOM * x, CY + ZOOM * y


class Box:
    """A part of the map at another scale, also flat: place on screen, pixels per km, and the km at its middle."""
    def __init__(self, x, y, w, h, scale, east, south):
        self.box, self.scale = (x, y, w, h), scale
        self.x, self.y = x + w / 2 - scale * east, y + h / 2 - scale * south

    def __call__(self, lat, lon):
        x, y = km(lat, lon)
        return self.x + self.scale * x, self.y + self.scale * y

    def holds(self, p, margin):
        x, y, w, h = self.box
        return x + margin < p[0] < x + w - margin and y + margin < p[1] < y + h - margin


_x, _y = zip(*(km(s["lat"], s["lon"]) for s in st if s["name"] in DELAWARE))
assert len(_x) == 4, "a Delaware station is missing"
boxes = [Box(1330, 620, 560, 400, 58, -.2, 0), Box(28, 830, 370, 220, 11.5, (max(_x) + min(_x)) / 2, (max(_y) + min(_y)) / 2)]  # Center City and Delaware


def measure(p):
    d = [0.0]
    for a, b in zip(p, p[1:]):
        d.append(d[-1] + math.dist(a, b))
    return d


def at(p, d, t):
    t = max(0, min(d[-1], t))
    lo, hi = 0, len(d) - 2
    while lo < hi:
        m = (lo + hi + 1) // 2
        lo, hi = (m, hi) if d[m] <= t else (lo, m - 1)
    f = (t - d[lo]) / ((d[lo + 1] - d[lo]) or 1)
    return p[lo][0] + (p[lo + 1][0] - p[lo][0]) * f, p[lo][1] + (p[lo + 1][1] - p[lo][1]) * f


def smooth(p, k):
    out = []
    for i in range(len(p)):
        w = min(k, i, len(p) - 1 - i)
        q = p[i - w:i + w + 1]
        out.append((sum(a for a, _ in q) / len(q), sum(b for _, b in q) / len(q)))
    return out


def simplify(p, tol):
    if len(p) < 3:
        return p
    keep, todo = {0, len(p) - 1}, [(0, len(p) - 1)]
    while todo:
        i, j = todo.pop()
        (ax, ay), (bx, by) = p[i], p[j]
        q = math.hypot(bx - ax, by - ay)
        far, best = tol, None
        for k in range(i + 1, j):
            x, y = p[k]
            e = abs((bx - ax) * (ay - y) - (ax - x) * (by - ay)) / q if q > 1e-9 else math.hypot(x - ax, y - ay)
            if e > far:
                far, best = e, k
        if best:
            keep.add(best)
            todo += [(i, best), (best, j)]
    return [p[i] for i in sorted(keep)]


def nearest(p, d, q, lo=0.0):
    best = (1e9, 0)
    for i in range(len(p) - 1):
        (ax, ay), (bx, by) = p[i], p[i + 1]
        n = (bx - ax) ** 2 + (by - ay) ** 2
        f = max(0, min(1, ((q[0] - ax) * (bx - ax) + (q[1] - ay) * (by - ay)) / n)) if n else 0
        t = d[i] + f * (d[i + 1] - d[i])
        if t >= lo:
            e = math.hypot(q[0] - ax - f * (bx - ax), q[1] - ay - f * (by - ay))
            best = min(best, (e, t))
    return best


# SEPTA's own track shapes: the longest common one for each route.
real = {}
for name, want in (("google_rail.zip", None), ("google_bus.zip", {"L1", "B1", "B3", "T1", "T4"})):
    z = zipfile.ZipFile(io.BytesIO(gtfs.read(name)))
    table = lambda f: csv.DictReader(io.TextIOWrapper(z.open(f), encoding="utf-8-sig"))
    use = defaultdict(lambda: defaultdict(int))
    for t in table("trips.txt"):
        if want is None or t["route_id"] in want:
            use[t["route_id"]][t["shape_id"]] += 1
    pick = {max(v, key=v.get): r for r, v in use.items()}
    raw = defaultdict(list)
    for p in table("shapes.txt"):
        if p["shape_id"] in pick:
            raw[pick[p["shape_id"]]].append((int(p["shape_pt_sequence"]), float(p["shape_pt_lat"]), float(p["shape_pt_lon"])))
    for r, p in raw.items():
        real[r] = [(a, b) for _, a, b in sorted(p)]

idx = {(s["sys"], s["name"]): i for i, s in enumerate(st)}
G, SUB, JEF, TEM, NB, WJ, FR, MP, EP, JK, GL, PM = (idx["R", n] for n in (
    "Gray 30th St Station", "Suburban Station", "Jefferson Station", "Temple University", "North Broad", "Wayne Junction",
    "Fern Rock Transit Center", "Melrose Park", "Elkins Park", "Jenkintown-Wyncote", "Glenside", "Penn Medicine Station"))
path = {l["name"]: l["path"] for l in lines}
after = lambda line, s: path[line][path[line].index(s) + 1:]
# name, color, route shape, station it leaves from, its stations
branches = [
    ("trunk", "rail", "LAN", None, [G, SUB, JEF, TEM, NB, WJ, FR, MP, EP, JK, GL]),
    ("pm", "rail", "MED", G, [PM]),
    ("paoli", "green", "PAO", G, after("Paoli/Thorndale", G)), ("cynwyd", "lime", "CYN", G, after("Cynwyd", G)),
    ("trenton", "pink", "TRE", G, after("Trenton", G)), ("chw", "red", "CHW", G, after("Chestnut Hill West", G)),
    ("media", "yellow", "MED", PM, after("Media/Wawa", PM)), ("wilmington", "magenta", "WIL", PM, after("Wilmington/Newark", PM)),
    ("airport", "violet", "AIR", PM, after("Airport", PM)),
    ("norristown", "magenta", "NOR", NB, after("Manayunk/Norristown", NB)), ("che", "lime", "CHE", WJ, after("Chestnut Hill East", WJ)),
    ("fox", "magenta", "FOX", WJ, after("Fox Chase", WJ)), ("lansdale", "green", "LAN", GL, after("Lansdale/Doylestown", GL)),
    ("warminster", "yellow", "WAR", GL, after("Warminster", GL)), ("westtrenton", "violet", "WTR", JK, after("West Trenton", JK)),
    ("L", "L", "L1", None, path["Market-Frankford Line"]), ("B", "B", "B1", None, path["Broad Street Line"]),
    ("spur", "B", "B3", path["Broad-Ridge Spur"][-3], path["Broad-Ridge Spur"][-2:]),
]
def side(p, o):
    out = []
    for i in range(len(p)):
        a, b = p[max(0, i - 2)], p[min(len(p) - 1, i + 2)]
        q = math.dist(a, b) or 1
        out.append((p[i][0] - (b[1] - a[1]) / q * o, p[i][1] + (b[0] - a[0]) / q * o))
    return out


draw = lambda p: "M" + "L".join("%.1f %.1f" % q for q in p)


def arrange(project, OFF, GAP, CLEAR, room):
    """Lay out every track and light. OFF is half the gap between tracks, GAP the station spacing along
    a line, CLEAR the spacing to anything else, and room how far to part the L and the rail tunnel."""
    small = project is not boxes[0]
    home = [project(s["lat"], s["lon"]) for s in st]
    shape = {r: [project(*q) for q in p] for r, p in real.items()}
    cx, cy = project(LAT, LON)

    def nudge(p, key):
        """The rail tunnel and the L are a block apart downtown: open a little room between them."""
        wide, high, down, up = room
        by = down if key == "L" else -up if key == "rail" else 0
        return [(x, y + by * math.exp(-((x - cx) / wide) ** 2 - ((y - cy) / high) ** 2)) for x, y in p] if by else p

    route, spots, GAPS = {}, {}, {}
    for name, key, r, start, ss in branches:
        p = shape[r]
        d = measure(p)
        ends = ([start] if start is not None else []) + ss
        a, b = nearest(p, d, home[ends[0]])[1], nearest(p, d, home[ends[-1]])[1]
        if a > b:
            p = p[::-1]; d = measure(p); a, b = d[-1] - a, d[-1] - b
        n = max(2, round((b - a) / 2))
        p = nudge(smooth([at(p, d, a + (b - a) * i / n) for i in range(n + 1)], 3), key)
        if name == "airport":  # the terminals curl tightly: run the last stretch out straight so the lights fit
            dd = measure(p)
            p = [at(p, dd, i * 2) for i in range(int((dd[-1] - 14) / 2))]
            p = smooth(p + [(p[-1][0] + 2 * i, p[-1][1]) for i in range(1, 19)], 3)
        route[name] = p
        d = measure(p)
        GAPS[name] = {"airport": 10, "norristown": 9.5, "chw": 9}.get(name, GAP) if small else GAP
        t, out = 0.0, []
        for s in ss:
            e, t = nearest(p, d, home[s], t)
            out.append(t)
        spots[name] = out

    # Where two branches leave a station together, draw the shared part once, in gold.
    shared, begin = [], {b[0]: 0 for b in branches}
    for i, (name, key, _, start, ss) in enumerate(branches):
        if start is None:
            continue
        p = route[name]
        for other, okey, _, ostart, _ in branches:
            if other == name or key == "rail" or (ostart != start and other != "trunk"):
                continue
            q = route[other]; dq = measure(q)
            k = 0
            while k < len(p) and nearest(q, dq, p[k])[0] < OFF * .87:
                k += 1
            begin[name] = max(begin[name], k)
        if begin[name] > 3:
            shared.append(p[:begin[name] + 1])

    # Slide stations along their own track until lights stop touching. The track never moves.
    ends = {b[0]: (measure(route[b[0]])[-1]) for b in branches}
    want = {n: list(v) for n, v in spots.items()}
    dist = {n: measure(p) for n, p in route.items()}
    place = {}
    for name, *_ , ss in branches:
        for s, t in zip(ss, spots[name]):
            place[s] = at(route[name], dist[name], t)
    for _ in range(150):
        for name, key, _, start, ss in branches:
            t, GAP = spots[name], GAPS[name]
            for k, s in enumerate(ss):
                lo = t[k - 1] + GAP if k else (GAP if start is not None else 0)
                hi = t[k + 1] - GAP if k + 1 < len(t) else ends[name]
                best = None
                for step in (0, -1.5, 1.5, -.5, .5):
                    x = t[k] + step
                    q = at(route[name], dist[name], x) if 0 <= x <= ends[name] else None
                    if not q:
                        continue
                    cost = abs(x - want[name][k]) * .25 + 4 * max(0, lo - x) + 4 * max(0, x - hi)
                    for o, v in place.items():
                        if o != s and abs(v[0] - q[0]) < 22 and abs(v[1] - q[1]) < 22:
                            same = o in ss or o == start
                            cost += 3 * max(0, (GAP if same else CLEAR + 2 * OFF) - math.dist(v, q))
                    if best is None or cost < best[0] - 1e-9:
                        best = (cost, x, q)
                t[k], place[s] = best[1], best[2]
    moved = sorted(((abs(a - b), st[s]["name"]) for n, *_, ss in branches for a, b, s in zip(spots[n], want[n], ss)), reverse=True)

    leds, own = [None] * (2 * len(st)), [None] * len(st)
    for name, key, _, start, ss in branches:
        p, d = route[name], dist[name]
        for s, t in zip(ss, spots[name]):
            a, b, c = at(p, d, t - 3), at(p, d, t + 3), at(p, d, t)
            q = math.dist(a, b) or 1
            n = (-(b[1] - a[1]) / q, (b[0] - a[0]) / q)
            own[s] = key
            leds[2 * s] = (c[0] + OFF * n[0], c[1] + OFF * n[1])
            leds[2 * s + 1] = (c[0] - OFF * n[0], c[1] - OFF * n[1])
    tracks = []
    for name, key, *_ in branches:
        for o in (OFF, -OFF):
            tracks.append([key, draw(simplify(side(route[name], o)[max(0, begin[name] - 1):], .15))])
    for p in shared:
        for o in (OFF, -OFF):
            tracks.append(["shared", draw(simplify(side(p, o), .15))])

    near = sorted((math.dist(leds[i], leds[j]), st[i // 2]["name"], st[j // 2]["name"])
                  for i in range(len(leds)) for j in range(i) if i // 2 != j // 2)
    print("closest lights", [(round(d, 1), a, b) for d, a, b in near[:8]], "| under 5:", sum(d < 5 for d, *_ in near))
    print("stations moved most (px)", [(round(d, 1), n) for d, n in moved[:8]])
    return leds, tracks, route, own


leds, tracks, route, own = arrange(project, 3, 8.5, 7, (40, 24, 5.5, 4.5))
details = [arrange(boxes[0], 5, 14, 12, (150, 80, 5, 5))[:2], arrange(boxes[1], 3, 8.5, 7, (40, 24, 5.5, 4.5))[:2]]
for n, (spots, _) in enumerate(details):
    for i, s in enumerate(st):
        if not all(boxes[n].holds(p, 10) for p in spots[2 * i:2 * i + 2]) or n == 1 and s["name"] not in DELAWARE:
            spots[2 * i] = spots[2 * i + 1] = None
xs, ys = [p[0] for p in leds], [p[1] for p in leds]
print("network spans x %.0f-%.0f, y %.0f-%.0f" % (min(xs), max(xs), min(ys), max(ys)))


# Background from the US Census Bureau (TIGER/Line and Gazetteer, public domain).
def shapes(name, want):
    """Yield (record, parts) from a zipped shapefile, for records that want() accepts."""
    z = zipfile.ZipFile(os.path.join(folder, name))
    stem = next(n[:-4] for n in z.namelist() if n.endswith(".shp"))
    db = z.read(stem + ".dbf")
    count, head, size = struct.unpack("<IHH", db[4:12])
    fields, o, q = [], 32, 1
    while db[o] != 13:
        fields.append((db[o:o + 11].split(b"\0")[0].decode(), q, db[o + 16]))
        q += db[o + 16]; o += 32
    shp, pos = z.read(stem + ".shp"), 100
    for i in range(count):
        n = struct.unpack(">i", shp[pos + 4:pos + 8])[0] * 2
        row = db[head + i * size:head + (i + 1) * size]
        rec = {f: row[s:s + w].decode("utf-8", "replace").strip() for f, s, w in fields}
        body, pos = pos + 8, pos + 8 + n
        if struct.unpack_from("<i", shp, body)[0] == 0 or not want(rec, struct.unpack_from("<4d", shp, body + 4)):
            continue
        np, pts = struct.unpack_from("<2i", shp, body + 36)
        starts = list(struct.unpack_from("<%di" % np, shp, body + 44)) + [pts]
        xy = struct.unpack_from("<%dd" % (2 * pts), shp, body + 44 + 4 * np)
        yield rec, [[(xy[2 * k + 1], xy[2 * k]) for k in range(s, e)] for s, e in zip(starts, starts[1:])]


def chain(ways):
    """Join ways that share end points, to draw fewer, longer lines."""
    ways = [list(w) for w in ways if len(w) > 1]
    starts = defaultdict(list)
    for i, w in enumerate(ways):
        starts[w[0]].append(i)
    ends_at, used, out = {w[-1] for w in ways}, set(), []
    for i in sorted(range(len(ways)), key=lambda i: ways[i][0] in ends_at):
        if i in used:
            continue
        used.add(i)
        w = ways[i]
        while (nxt := next((j for j in starts[w[-1]] if j not in used), None)) is not None:
            used.add(nxt)
            w = w + ways[nxt][1:]
        out.append(w)
    return out


onscreen = lambda p: any(-30 < x < W + 30 and -30 < y < H + 30 for x, y in p)
box = lambda _, b: b[2] > -76.9 and b[0] < -73.8 and b[3] > 39.4 and b[1] < 40.7
major, named = [], defaultdict(list)
for rec, parts in shapes("roads.zip", box):
    if rec["RTTYP"] != "I" and "Tpke" not in rec["FULLNAME"]:
        continue
    major.extend(parts)
    named[rec["FULLNAME"].replace("I- ", "I-")] += [project(*q) for p in parts for q in p]


def paths(ways):
    out = []
    for w in chain(ways):
        p = simplify([project(*q) for q in w], .5)
        if onscreen(p) and measure(p)[-1] > 2:
            out.append("M" + "L".join("%.1f %.1f" % q for q in p))
    return "".join(out)


def area(p):
    return abs(sum(a[0] * b[1] - b[0] * a[1] for a, b in zip(p, p[1:] + p[:1]))) / 2


def patches(parts, tol, least):
    """Closed shapes big enough to see, as one path."""
    out = []
    for w in parts:
        p, h = [project(*c) for c in w], len(w) // 2
        if not onscreen(p) or area(p) < least:
            continue
        q = simplify(p[:h + 1], tol)[:-1] + simplify(p[h:], tol)
        if len(q) > 3:
            out.append("M" + "L".join("%.1f %.1f" % c for c in q) + "Z")
    return "".join(out)


water = []
for f in sorted(os.listdir(folder)):
    if f.startswith("water_"):
        for rec, parts in shapes(f, lambda r, _: True):
            river = re.match(r"(Delaware|Schuylkill) Riv", rec["FULLNAME"])
            water.append(patches(parts, .35 if river else .5, 0 if river else 14))
parks, airports, minor, counties = [], [], [], []
for state in ("42", "34", "10", "24"):
    for rec, parts in shapes("parks_%s.zip" % state, box):
        if "K2180" <= rec["MTFCC"] <= "K2190" or rec["MTFCC"] in ("K2561", "K2582"):  # parks, golf courses, cemeteries
            parks.append(patches(parts, .5, 16))
        elif rec["MTFCC"] in ("K2451", "K2457"):
            airports.append(patches(parts, .5, 30))
    minor += [p for rec, parts in shapes("main_%s.zip" % state, box) if rec["MTFCC"] == "S1200" for p in parts]
for rec, parts in shapes("counties.zip", box):
    d = patches(parts, .6, 50)
    if d:
        counties.append([rec["NAME"], rec["STUSPS"], d])
seen, lesser = set(), []
for w in chain(minor):
    p = simplify([project(*q) for q in w], .8)
    key = tuple(sorted(((round(p[0][0]), round(p[0][1])), (round(p[-1][0]), round(p[-1][1])))))
    if onscreen(p) and measure(p)[-1] > 22 and key not in seen:
        seen.add(key)
        lesser.append("M" + "L".join("%.0f %.0f" % q for q in p))
print("sizes KB: parks %d, airports %d, minor roads %d, counties %d" % tuple(len("".join(x)) // 1024 for x in (parks, airports, lesser, [c[2] for c in counties])), [c[:2] for c in counties])
roads = paths(major)
print("sizes KB: roads %d, water %d" % (len(roads) // 1024, sum(map(len, water)) // 1024))

# Names, kept clear of tracks, lights, the title and each other.
spot_of = {}
with zipfile.ZipFile(os.path.join(folder, "places.zip")) as z:
    for row in csv.DictReader(io.TextIOWrapper(z.open(z.namelist()[0]), encoding="utf-8-sig"), delimiter="\t"):
        row = {k.strip(): (v or "").strip() for k, v in row.items() if k}
        n = re.sub(r" (city|borough|town|CDP|village|municipality)$", "", row["NAME"])
        spot_of[row["USPS"], n] = project(float(row["INTPTLAT"]), float(row["INTPTLONG"]))
solid = [q for p in route.values() for q in p[::3]] + [tuple(q) for q in leds]
taken = [(60, 30, 520, 180), (700, 1020, 1220, 1080)] + [(x, y, x + w, y + h) for x, y, w, h in (b.box for b in boxes)]  # title, view buttons, boxes
names = []
for name, sys_, text, dx, dy, anchor in LABELS:
    i = idx[sys_, name]
    x, y = (leds[2 * i][0] + leds[2 * i + 1][0]) / 2 + dx, (leds[2 * i][1] + leds[2 * i + 1][1]) / 2 + dy
    names.append([text, round(x), round(y), anchor, own[i]])
    w = len(text) * 8.6
    x -= {"start": 0, "middle": w / 2, "end": w}[anchor]
    taken.append((x, y - 14, x + w, y + 4))

boxnames = []
for (spots, _), labels in zip(details, BOX_LABELS):
    boxnames.append([])
    for name, sys_, text, dx, dy, anchor in labels:
        (x, y), (x1, y1) = spots[2 * idx[sys_, name]], spots[2 * idx[sys_, name] + 1]
        boxnames[-1].append([text, round((x + x1) / 2 + dx), round((y + y1) / 2 + dy), anchor, own[idx[sys_, name]]])


def fit(text, x, y, per, pad):
    w = len(text) * per
    for x0, y0 in ((x - w / 2, y + 4), (x + 8, y + 4), (x - w - 8, y + 4), (x - w / 2, y + 19), (x - w / 2, y - 10), (x + 16, y + 16),
                   (x - w - 16, y - 8), (x + 16, y - 8), (x - w - 16, y + 16), (x + 22, y + 26), (x - w - 24, y - 18)):
        b = (x0 - 3, y0 - 11, x0 + w + 3, y0 + 3)
        if b[0] < 20 or b[2] > W - 20 or b[1] < 12 or b[3] > H - 12:
            continue
        if any(b[0] < c[2] + pad and c[0] - pad < b[2] and b[1] < c[3] + 5 and c[1] - 5 < b[3] for c in taken):
            continue
        if any(b[0] - 5 < p < b[2] + 5 and b[1] - 4 < q < b[3] + 4 for p, q in solid):
            continue
        taken.append(b)
        return [text, round(x0), round(y0)]


towns, missing = [], []
for state, n in [("PA", x) for x in ("West Chester", "King of Prussia", "Phoenixville", "Chester", "Media", "Lansdale", "Levittown", "Ardmore")] + [("DE", "Wilmington"), ("NJ", "Camden"), ("NJ", "Cherry Hill Mall"), ("NJ", "Burlington")]:
    at_ = spot_of.get((state, n))
    got = at_ and fit(n.replace(" Mall", ""), *at_, 6.3, 12)
    towns.append(got) if got else missing.append(n)
signs = []
for n, text, la, lo in [("I-95", "I-95", 39.83, -75.45), ("I-95", "I-95", 40.06, -74.98), ("I-76", "I-76", 40.04, -75.30), ("I-476", "I-476", 39.97, -75.36),
                        ("I-476", "I-476", 40.27, -75.36), ("I-295", "I-295", 39.93, -74.97), ("I-295", "I-295", 39.80, -75.25),
                        ("I-276", "Turnpike", 40.14, -75.17), ("New Jersey Tpke", "NJ Turnpike", 40.05, -74.75)]:
    if not named.get(n):
        missing.append(text + " (" + n + ")")
        continue
    x, y = project(la, lo)
    for q in sorted(named[n], key=lambda q: math.dist(q, (x, y)))[:400:8]:
        got = fit(text, q[0], q[1] - 12, 6, 10)
        if got:
            signs.append(got)
            break
    else:
        missing.append(text)
print("names", len(towns), "signs", len(signs), "left out", missing)

assert own == [s["key"] for s in st], "colors differ from web/board.json"
compact = lambda x: json.dumps(x, separators=(",", ":"))
rows = lambda items: "[\n" + ",\n".join(map(compact, items)) + "\n]"
with open("web/map.json", "w", encoding="utf-8", newline="\n") as f:
    f.write('{"leds":%s,\n"tracks":%s,\n"ends":%s,\n"towns":%s,\n"signs":%s,\n"roads":%s,\n"minor":%s,\n"parks":%s,\n"airports":%s,\n"counties":%s,\n"water":%s,\n"boxes":%s}\n' % (
        compact([[round(x, 1), round(y, 1)] for x, y in leds]), rows({"key": k, "d": d} for k, d in tracks),
        rows(names), rows(towns), rows(signs), compact(roads), compact("".join(lesser)), compact("".join(parks)), compact("".join(airports)),
        rows(counties), compact("".join(water)),
        # zoom and at turn places on the map into places in the box
        rows({"box": b.box, "zoom": round(b.scale / ZOOM, 5), "at": [round(b.x - CX * b.scale / ZOOM, 2), round(b.y - CY * b.scale / ZOOM, 2)],
              "leds": [p and [round(p[0], 1), round(p[1], 1)] for p in spots], "tracks": [{"key": k, "d": d} for k, d in lines_], "ends": ends_}
             for b, (spots, lines_), ends_ in zip(boxes, details, boxnames))))


# Trolleys and PATCO are only in the Center City view. Their stations are numbered after the others.
first = len(st)
TROLLEY = ["13th St", "15th St/City Hall", "19th St", "22nd St", "Drexel Station at 30th St", "33rd St", "36th-Sansom", "37th-Spruce", "40th St Portal", "36th St Portal"]
PATCO = ["15-16th and Locust", "12-13th and Locust", "9-10th and Locust", "8th and Market", "Franklin Square"]


def stops(z, names, sys_):
    found = {}
    for row in csv.DictReader(io.TextIOWrapper(z.open("stops.txt"), encoding="utf-8-sig")):
        if row["stop_name"] in names:
            found.setdefault(row["stop_name"], []).append((float(row["stop_lat"]), float(row["stop_lon"])))
    for n in names:
        la, lo = (sum(v) / len(v) for v in zip(*found[n]))
        st.append({"name": n, "sys": sys_, "key": sys_, "lat": round(la, 6), "lon": round(lo, 6)})
        own.append(sys_)


stops(zipfile.ZipFile(io.BytesIO(gtfs.read("google_bus.zip"))), TROLLEY, "T")
with zipfile.ZipFile(os.path.join(folder, "patco.zip")) as z:
    stops(z, PATCO, "P")
    way = defaultdict(list)
    for p in csv.DictReader(io.TextIOWrapper(z.open("shapes.txt"), encoding="utf-8-sig")):
        way[p["shape_id"]].append((int(p["shape_pt_sequence"]), float(p["shape_pt_lat"]), float(p["shape_pt_lon"])))
    real["P"] = [(a, b) for _, a, b in sorted(max(way.values(), key=len))]
t_, p_ = (list(range(a, a + n)) for a, n in ((first, 10), (first + 10, 5)))
extra = [{"name": "Trolleys T2 to T5", "sys": "T", "key": "T", "path": t_[:9]}, {"name": "Trolley T1", "sys": "T", "key": "T", "path": t_[:6] + t_[9:]},
         {"name": "PATCO", "sys": "P", "key": "P", "path": p_}]
branches += [("trolley", "T", "T4", None, t_[:9]), ("t1", "T", "T1", t_[5], t_[9:]), ("patco", "P", "P", None, p_)]

# The Center City view: true to scale, and turned so Broad Street runs straight up.
SCALE, MX, MY = 290, 1015, 548  # pixels per km, City Hall on screen
ROOM, DEEP = 10, 32  # half the gap between tracks across and up the plan; the page flattens it, so more up
flat = lambda la, lo: ((lo - LON) * 111.32 * math.cos(math.radians(LAT)), -(la - LAT) * 110.57)
south = [i for i in path["Broad Street Line"] if 39.925 < st[i]["lat"] < 39.97]
u, v = (flat(st[i]["lat"], st[i]["lon"]) for i in (south[0], south[-1]))
turn = math.atan2(v[0] - u[0], v[1] - u[1])


def close(la, lo):
    x, y = flat(la, lo)
    return MX + SCALE * (x * math.cos(turn) - y * math.sin(turn)), MY + SCALE * (x * math.sin(turn) + y * math.cos(turn))


inside = lambda q, m: -m < q[0] < W + m and -m < q[1] < H + m
METRO = ("L", "B", "T", "P")
cleds, ctracks, cnames, drawn = [None] * (2 * len(st)), [], [], []
for name, key, r, start, ss in branches:
    p = [close(*q) for q in real[r]]
    ends_ = ([start] if start is not None else []) + ss
    d = measure(p)
    a, b = (nearest(p, d, close(st[i]["lat"], st[i]["lon"]))[1] for i in (ends_[0], ends_[-1]))
    if a > b:
        p = p[::-1]; d = measure(p); a, b = d[-1] - a, d[-1] - b
    a, b = (0 if name == "patco" and a < 900 else a), (d[-1] if name in ("trolley", "t1", "patco") else b)  # these run on past their last station here
    p = [at(p, d, a + 4 * i) for i in range(int((b - a) / 4) + 1)]
    near_ = [i for i, q in enumerate(p) if inside(q, 60)]
    if len(near_) < 2:
        continue
    p = smooth(p[near_[0]:near_[-1] + 1], 9 if key == "T" else 4)
    d = measure(p)
    for s in ss:
        h = close(st[s]["lat"], st[s]["lon"])
        if not inside(h, -25):
            continue
        t = nearest(p, d, h)[1]
        if st[s]["sys"] == "B" and st[s]["name"] == "8th-Market":  # right on top of the L station
            t = d[-1] - 34
        if st[s]["name"] == "36th St Portal":  # moved up the line, clear of 36th-Sansom
            t += 85
        a, b, c = at(p, d, t - 5), at(p, d, t + 5), at(p, d, t)
        q = math.dist(a, b) or 1
        n = (-(b[1] - a[1]) / q * ROOM, (b[0] - a[0]) / q * DEEP)
        cleds[2 * s] = [round(c[0] + n[0], 1), round(c[1] + n[1], 1)]
        cleds[2 * s + 1] = [round(c[0] - n[0], 1), round(c[1] - n[1], 1)]
        cnames.append([s, round(c[0]), round(c[1]), key])
    k = 0  # skip the part already drawn for another branch
    if start is not None and key not in METRO:
        while k < len(p) and any(nearest(q, e, p[k])[0] < 7 for q, e in drawn):
            k += 1
    if key not in METRO:
        drawn.append((p, d))
    if len(p) - k > 2:
        for o in (1, -1):
            rail_ = [(x + (u - x) * ROOM, y + (v - y) * DEEP) for (x, y), (u, v) in zip(p, side(p, o))]
            ctracks.append([key if key in METRO else "rail", draw(simplify(rail_[max(0, k - 1):], .3))])

grid, big = [], []
for f in ("streets_42101.zip", "streets_34007.zip"):
    for rec, parts in shapes(f, lambda r, b: r["MTFCC"] in ("S1100", "S1200", "S1400") and b[2] > -75.23 and b[0] < -75.10 and b[3] > 39.92 and b[1] < 39.985):
        (grid if rec["MTFCC"] == "S1400" else big).extend(parts)


def streets(ways):
    out = []
    for w in chain(ways):
        p = simplify([close(*q) for q in w], .7)
        if any(inside(q, 10) for q in p) or any(inside(((a[0] + b[0]) / 2, (a[1] + b[1]) / 2), 10) for a, b in zip(p, p[1:])):
            out.append("M" + "L".join("%.0f %.0f" % q for q in p))
    return "".join(out)


cwater = []
for f in ("water_42101.zip", "water_34007.zip"):
    for rec, parts in shapes(f, lambda r, _: re.match(r"(Delaware|Schuylkill) Riv", r["FULLNAME"])):
        for w in parts:
            h = len(w) // 2
            q = simplify([close(*c) for c in w[:h + 1]], .6)[:-1] + simplify([close(*c) for c in w[h:]], .6)
            if any(inside(c, 300) for c in q):
                cwater.append("M" + "L".join("%.0f %.0f" % c for c in q) + "Z")
with open("web/center.json", "w", encoding="utf-8", newline="\n") as f:
    f.write('{"leds":%s,\n"tracks":%s,\n"stations":%s,\n"extra":%s,\n"grid":%s,\n"main":%s,\n"water":%s}\n' % (
        compact(cleds), rows({"key": k, "d": d} for k, d in ctracks), rows(cnames), compact({"stations": st[first:], "lines": extra}),
        compact(streets(grid)), compact(streets(big)), compact("".join(cwater))))
print("Center City: turned %.1f degrees," % math.degrees(turn), [(st[s]["name"], s, x, y) for s, x, y, _ in cnames])
