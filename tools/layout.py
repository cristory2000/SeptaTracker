"""Work out where every light and track sits on the board.

Rewrites web/board.json in place, keeping its stations, coordinates and lines.
Run it from the project folder after changing a route or color below:

    python tools/layout.py
"""
import json, math, sys

FILE = sys.argv[1] if len(sys.argv) > 1 else "web/board.json"
board = json.load(open(FILE, encoding="utf-8"))
st, lines = board["stations"], board["lines"]
idx = {(s["sys"], s["name"]): i for i, s in enumerate(st)}
OFF, CLEAR = 5.6, 16
path = {l["name"]: l["path"] for l in lines}
G, SUB, JEF, TEM, NB, WJ, FR, MP, EP, JK, GL, PM = (idx["R", n] for n in (
    "Gray 30th St Station", "Suburban Station", "Jefferson Station", "Temple University", "North Broad", "Wayne Junction",
    "Fern Rock Transit Center", "Melrose Park", "Elkins Park", "Jenkintown-Wyncote", "Glenside", "Penn Medicine Station"))


def after(line, s):
    p = path[line]
    return p[p.index(s) + 1:]


# name, system, station it leaves from, corners, stations, distance to the first one (or exact distances)
B = path["Broad Street Line"]
SPUR = path["Broad-Ridge Spur"]
branches = [
    ("trunk", "R", None, [(960, 622), (1160, 622), (1200, 582), (1200, 215)], [G, SUB, JEF, TEM, NB, WJ, FR, MP, EP, JK],
     [0, 70, 180, 303.6, 408.6, 468.6, 538.6, 566.9, 595.3, 623.6]),
    ("paoli", "R", G, [(960, 622), (830, 622), (650, 442), (440, 442), (290, 592), (130, 592)], after("Paoli/Thorndale", G), 170),
    ("cynwyd", "R", G, [(960, 622), (860, 522), (860, 466)], after("Cynwyd", G), 128),
    ("chw", "R", G, [(960, 622), (960, 571), (1060, 471), (1060, 440), (920, 300), (920, 262)], after("Chestnut Hill West", G), 222),
    ("trenton", "R", G, [(960, 622), (960, 571), (1060, 471), (1480, 471), (1560, 391), (1680, 391), (1780, 291), (1780, 235)], after("Trenton", G), 278),
    ("pm", "R", G, [(960, 622), (900, 682)], [PM], [84.85]),
    ("media", "R", PM, [(900, 682), (760, 682), (660, 782), (520, 782), (470, 732), (370, 732)], after("Media/Wawa", PM), None),
    ("wilmington", "R", PM, [(900, 682), (750, 832), (640, 832), (470, 1002), (225, 1002)], after("Wilmington/Newark", PM), 90),
    ("airport", "R", PM, [(900, 682), (900, 860), (850, 910), (800, 910)], after("Airport", PM), 160),
    ("norristown", "R", NB, [(1200, 430), (1151, 381), (880, 381), (800, 301), (680, 301), (640, 261)], after("Manayunk/Norristown", NB), None),
    ("che", "R", WJ, [(1200, 370), (1181, 351), (1060, 351), (1000, 291), (1000, 245)], after("Chestnut Hill East", WJ), None),
    ("fox", "R", WJ, [(1200, 370), (1240, 330), (1320, 330), (1370, 280)], after("Fox Chase", WJ), None),
    ("glenside", "R", JK, [(1200, 215), (1160, 175)], [GL], [56.57]),
    ("lansdale", "R", GL, [(1160, 175), (930, 175), (860, 105), (890, 75), (1090, 75)], after("Lansdale/Doylestown", GL), None),
    ("warminster", "R", GL, [(1160, 175), (1160, 150), (1190, 120), (1300, 120), (1340, 80)], after("Warminster", GL), None),
    ("westtrenton", "R", JK, [(1200, 215), (1580, 215), (1650, 145), (1740, 145)], after("West Trenton", JK), None),
    ("L", "L", None, [(690, 653), (1250, 653), (1280, 623), (1280, 530), (1400, 410), (1400, 370)], path["Market-Frankford Line"], "even"),
    ("B", "B", None, [(1150, 270), (1090, 330), (1090, 880)], B, "even"),
    ("spur", "B", SPUR[-3], [(1090, 577.7), (1102.3, 590), (1157, 590)], SPUR[-2:], [41, 70]),
]


def measure(pts):
    d = [0.0]
    for a, b in zip(pts, pts[1:]):
        d.append(d[-1] + math.dist(a, b))
    return d


def point(pts, t):
    d = measure(pts)
    k = max(0, min(len(pts) - 2, next((i for i in range(len(pts) - 1) if t <= d[i + 1] + 1e-9), len(pts) - 2)))
    f = (t - d[k]) / (d[k + 1] - d[k])
    a, b = pts[k], pts[k + 1]
    u = ((b[0] - a[0]) / (d[k + 1] - d[k]), (b[1] - a[1]) / (d[k + 1] - d[k]))
    return (a[0] + (b[0] - a[0]) * f, a[1] + (b[1] - a[1]) * f), u


def crossings(i):
    """Distances along branch i where another branch crosses it, or it turns."""
    out, pts = [], branches[i][3]
    d = measure(pts)
    for j, other in enumerate(branches):
        if i == j:
            continue
        for k in range(len(pts) - 1):
            for q in range(len(other[3]) - 1):
                (ax, ay), (bx, by), (cx, cy), (ex, ey) = pts[k], pts[k + 1], other[3][q], other[3][q + 1]
                den = (bx - ax) * (ey - cy) - (by - ay) * (ex - cx)
                if abs(den) < 1e-6:
                    continue
                f = ((cx - ax) * (ey - cy) - (cy - ay) * (ex - cx)) / den
                g = ((cx - ax) * (by - ay) - (cy - ay) * (bx - ax)) / den
                if 0 <= f <= 1 and 0 <= g <= 1:
                    t = d[k] + f * (d[k + 1] - d[k])
                    if t > 1:
                        square = abs((bx - ax) * (ex - cx) + (by - ay) * (ey - cy)) < 1e-6
                        out.append((t, CLEAR if square else 30))
    if branches[i][0] == "westtrenton":  # keep Yardley out of the Delaware
        pass
    return out


R0, LAT, LON = 4.0, 39.9526, -75.1652


def squash(i):
    s = st[i]
    x, y = (s["lon"] - LON) * 111.32 * math.cos(math.radians(LAT)), (s["lat"] - LAT) * 110.57
    r = math.hypot(x, y) or 1e-9
    return x / r * math.log(1 + r / R0), y / r * math.log(1 + r / R0)


def spread(i):
    _, _, start, pts, ss, rule = branches[i]
    T = measure(pts)[-1]
    if isinstance(rule, list):
        return rule
    if rule == "even":
        t = [T * k / (len(ss) - 1) for k in range(len(ss))]
        if branches[i][0] == "B":
            return t
    else:  # half even, half by real distance
        chain = ([] if rule else [start]) + ss
        gaps = [math.dist(squash(a), squash(b)) for a, b in zip(chain, chain[1:])]
        mean = sum(gaps) / len(gaps)
        gaps = [.6 * mean + .4 * g for g in gaps]
        t, scale = [rule or 0], (T - (rule or 0)) / sum(gaps)
        for g in gaps:
            t.append(t[-1] + g * scale)
        if not rule:
            t = t[1:]
    want, bad = t[:], crossings(i)
    for _ in range(400):
        for k in range(len(t) - 1):
            lack = 18 - (t[k + 1] - t[k])
            if lack > 0:
                t[k] -= lack / 2; t[k + 1] += lack / 2
        t = [a + (b - a) * .05 for a, b in zip(t, want)]
        for c, room in bad:
            t = [x if abs(x - c) >= room else c + math.copysign(room, x - c) for x in t]
        if branches[i][0] == "westtrenton":
            t[-2] = min(t[-2], T - 62)
        t[-1] = T
        if rule == "even":
            t[0] = 0
    return t


def offset(pts, o):
    """The polyline moved o to the right of its direction, with mitred corners."""
    us = [((b[0] - a[0]) / math.dist(a, b), (b[1] - a[1]) / math.dist(a, b)) for a, b in zip(pts, pts[1:])]
    out = []
    for k, p in enumerate(pts):
        u, v = us[max(k - 1, 0)], us[min(k, len(us) - 1)]
        n, m = (-u[1], u[0]), (-v[1], v[0])
        c = 1 + n[0] * m[0] + n[1] * m[1]
        out.append((p[0] + o * (n[0] + m[0]) / c, p[1] + o * (n[1] + m[1]) / c))
    return out


KEY = {"paoli": "green", "lansdale": "green", "airport": "violet", "westtrenton": "violet", "wilmington": "magenta", "fox": "magenta",
       "media": "yellow", "warminster": "yellow", "cynwyd": "lime", "che": "lime", "norristown": "magenta", "chw": "red",
       "trenton": "pink", "L": "L", "B": "B", "spur": "B"}  # shared tracks are "rail"
LINE = {"Airport": "airport", "Cynwyd": "cynwyd", "Chestnut Hill West": "chw", "Paoli/Thorndale": "paoli", "Media/Wawa": "media",
        "Wilmington/Newark": "wilmington", "Trenton": "trenton", "Manayunk/Norristown": "norristown", "Chestnut Hill East": "che",
        "Lansdale/Doylestown": "lansdale", "Warminster": "warminster", "West Trenton": "westtrenton", "Fox Chase": "fox",
        "Market-Frankford Line": "L", "Broad Street Line": "B", "Broad-Ridge Spur": "B"}
own = [None] * len(st)
leds, place = [None] * (2 * len(st)), [None] * len(st)
for i, (name, sys_, start, pts, ss, rule) in enumerate(branches):
    ts = spread(i)
    assert len(ts) == len(ss), name
    for s, t in zip(ss, ts):
        (x, y), _ = point(pts, t)
        # Average the direction just before and after, so lights sit right on corners.
        T = measure(pts)[-1]
        (_, a), (_, b) = point(pts, max(0, t - 3)), point(pts, min(T, t + 3))
        c = 1 + a[0] * b[0] + a[1] * b[1]
        n = ((-a[1] - b[1]) / c, (a[0] + b[0]) / c)
        place[s], own[s] = (x, y), KEY.get(name, "rail")
        leds[2 * s] = (x + OFF * n[0], y + OFF * n[1])
        leds[2 * s + 1] = (x - OFF * n[0], y - OFF * n[1])
assert all(leds), [st[i]["name"] for i, p in enumerate(place) if p is None]
tracks = []
for name, sys_, start, pts, ss, rule in branches:
    for side in (0, 1):
        o = offset(pts, OFF if side == 0 else -OFF)
        if start is not None:  # leaving 30th Street westward, outbound uses the other light
            o.insert(0, leds[2 * start + (side ^ (start == G))])
        tracks.append([KEY.get(name, "rail"), "M" + "L".join("%.1f %.1f" % p for p in o)])
for o in (OFF, -OFF):  # both lines share this stretch, so it is neutral
    tracks.append(["shared", "M" + "L".join("%.1f %.1f" % p for p in offset([(960, 622), (960, 571), (1056, 475)], o))])
near = sorted((math.dist(leds[i], leds[j]), st[i // 2]["name"], st[j // 2]["name"])
              for i in range(len(leds)) for j in range(i) if i // 2 != j // 2)
print("lights", len(leds), "closest", [(round(d, 1), a, b) for d, a, b in near[:8]])

compact = lambda x: json.dumps(x, separators=(",", ":"))
rows = lambda items: "[\n" + ",\n".join(map(compact, items)) + "\n]"
spot = lambda p: [round(p[0], 1), round(p[1], 1)]
stations = [{"name": s["name"], "sys": s["sys"], "key": k, "lat": s["lat"], "lon": s["lon"],
             "leds": [spot(leds[2 * i]), spot(leds[2 * i + 1])]} for i, (s, k) in enumerate(zip(st, own))]
routes = [{"name": l["name"], "sys": l["sys"], "key": KEY[LINE[l["name"]]],
           "west": l["sys"] == "R" and l["path"].index(G) > l["path"].index(SUB), "path": l["path"]} for l in lines]
with open(FILE, "w", encoding="utf-8", newline="\n") as f:
    f.write('{"core":%s,\n"stations":%s,\n"lines":%s,\n"tracks":%s}\n' % (
        compact([G, SUB, JEF, TEM]), rows(stations), rows(routes), rows({"key": k, "d": d} for k, d in tracks)))
