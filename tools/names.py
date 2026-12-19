"""Find a spot for every station name on the circuit and map views.

Reads web/board.json and web/map.json and writes web/names.json. Run it from
the project folder after layout.py or realmap.py:

    python tools/names.py
"""
import json, math, random, re
from collections import defaultdict

SIZE, CHAR, HALF = 12, 6.3, 5  # font size, average letter width, half the letter height
W, H = 1920, 1080
load = lambda f: json.load(open(f, encoding="utf-8"))
board, realmap = load("web/board.json"), load("web/map.json")
st, lines = board["stations"], board["lines"]

# End-of-line names on the circuit view: text, position, anchor, color.
CIRCUIT_ENDS = [
    ["Doylestown", 1112, 81, "start", "green"], ["Warminster", 1362, 86, "start", "yellow"], ["West Trenton", 1762, 151, "start", "violet"],
    ["Trenton", 1780, 214, "middle", "pink"], ["Fox Chase", 1390, 280, "start", "teal"], ["Frankford", 1420, 376, "start", "L"],
    ["Chestnut Hill West", 898, 268, "end", "red"], ["Chestnut Hill East", 1020, 251, "start", "lime"], ["Norristown", 618, 262, "end", "magenta"],
    ["Cynwyd", 838, 472, "end", "lime"], ["Thorndale", 130, 624, "middle", "green"], ["Wawa", 348, 738, "end", "yellow"],
    ["Newark", 203, 1008, "end", "teal"], ["Airport", 778, 916, "end", "violet"], ["69th St", 668, 659, "end", "L"], ["NRG Station", 1112, 886, "start", "B"],
]
# Stations already named by those, except the Airport's, which names the whole airport.
ENDS = {"Doylestown", "Warminster", "West Trenton", "Trenton Transit Center", "Fox Chase", "Frankford Transit Center", "Chestnut Hill West",
        "Chestnut Hill East", "Norristown Elm Street", "Cynwyd", "Thorndale", "Wawa", "Newark DE", "69th St Transit Center", "NRG Station"}


def short(i):
    n, sys_ = st[i]["name"], st[i]["sys"]
    if n == "15th St/City Hall":
        return "City Hall" if sys_ == "B" else "15th St"
    n = n.replace("Gray 30th St Station", "30th St").replace("Drexel Station at 30th St", "30th St").replace("Norristown Transit Center", "Norristown TC").replace("Jenkintown-Wyncote", "Jenkintown")
    n = n.replace("Susquehanna-Dauphin", "Susquehanna").replace("North Philadelphia Amtrak", "N Phila Amtrak").replace("Kensington-Allegheny", "Allegheny")
    if sys_ == "B":  # the whole line runs under Broad Street
        n = n.removeprefix("Broad-")
    n = n.replace("North Philadelphia Septa", "North Phila").replace("North Philadelphia", "North Phila").replace("Airport Terminals ", "").replace("Airport Terminal ", "")
    return re.sub(r" Transit Center$| Station$|/Independence Hall$| University$| Lansdale$", "", n)


def along(a, b, step):
    n = max(1, round(math.dist(a, b) / step))
    return [(a[0] + (b[0] - a[0]) * k / n, a[1] + (b[1] - a[1]) * k / n) for k in range(n + 1)]


class Near:
    """Points in a grid, to find the ones close to a spot quickly."""
    def __init__(self, points):
        self.cells = defaultdict(list)
        for p in points:
            self.cells[int(p[0] // 16), int(p[1] // 16)].append(p)

    def closest(self, q):
        x, y = int(q[0] // 16), int(q[1] // 16)
        return min((math.dist(p, q) for i in (-1, 0, 1) for j in (-1, 0, 1) for p in self.cells.get((x + i, y + j), ())), default=99)


def place(leds, tracks, ends):
    rnd = random.Random(1)
    solid = []
    for t in tracks:
        p = [tuple(map(float, q.split())) for q in re.split("[ML]", t["d"]) if q]
        for a, b in zip(p, p[1:]):
            solid += along(a, b, 4)
    rails, lamps = Near(solid), Near([tuple(p) for p in leds])
    blocks = []
    for text, x, y, anchor, _ in ends:
        w = len(text) * 9.4
        x -= {"start": 0, "middle": w / 2, "end": w}[anchor]
        blocks += along((x, y - 6), (x + w, y - 6), 4)
    taken = Near(blocks)
    mid = [((leds[2 * i][0] + leds[2 * i + 1][0]) / 2, (leds[2 * i][1] + leds[2 * i + 1][1]) / 2) for i in range(len(st))]
    todo, seen = [], []
    for i in range(len(st)):
        n = short(i)
        if st[i]["name"] in ENDS or any(n == m and math.dist(mid[i], mid[j]) < 70 for m, j in seen):
            continue
        seen.append((n, i))
        todo.append(i)

    options = {}
    for i in todo:
        w, out = len(short(i)) * CHAR, []
        (x, y) = mid[i]
        spots = []
        for angle in (0, -45, 45):
            c, s = math.cos(math.radians(angle)), math.sin(math.radians(angle))
            for d in (12, 15, 19, 23):
                for lift in ((0, -6, 6) if angle == 0 else (0, -4, 4)):
                    spots.append((x + c * d - s * lift, y + s * d + c * lift, "start", angle, d))
                    spots.append((x - c * d - s * lift, y - s * d + c * lift, "end", angle, d))
        for d in (14, 17, 21):
            spots += [(x, y - d, "middle", 0, d), (x, y + d, "middle", 0, d)]
        for px, py, anchor, angle, d in spots:
            c, s = math.cos(math.radians(angle)), math.sin(math.radians(angle))
            a = {"start": 0, "middle": -w / 2, "end": -w}[anchor]
            body = along((px + c * a, py + s * a), (px + c * (a + w), py + s * (a + w)), 4)
            if any(not (14 < q[0] < W - 14 and 14 < q[1] < H - 14) or (q[0] > 1460 and q[1] > 900) or (770 < q[0] < 1150 and q[1] > 1020) for q in body):
                continue
            cost = (0 if angle == 0 else 4) + (d - 12) * .6
            for q in body:
                cost += 5 * (rails.closest(q) < HALF + 2.5) + 35 * (lamps.closest(q) < HALF + 5) + 40 * (taken.closest(q) < 13)
            out.append((cost, px, py, anchor, angle, body))
        options[i] = sorted(out, key=lambda o: o[0])

    beside = defaultdict(set)  # neighbors on a line look best set the same way
    for l in lines:
        for a, b in zip(l["path"], l["path"][1:]):
            if a in options and b in options:
                beside[a].add(b); beside[b].add(a)
    reach = {i: len(short(i)) * CHAR + 30 for i in todo}
    rivals = {i: [j for j in todo if j != i and math.dist(mid[i], mid[j]) < reach[i] + reach[j]] for i in todo}
    memo = {}

    def clash(i, a, j, b):
        key = (i, a, j, b) if i < j else (j, b, i, a)
        if key not in memo:
            p, q = options[i][a][5], options[j][b][5]
            memo[key] = sum(min(math.dist(u, v) for v in q) < 2 * HALF + 2.5 for u in p) if any(abs(p[0][k] - q[0][k]) < reach[i] + reach[j] for k in (0, 1)) else 0
        return memo[key]

    def total(i, a, now):
        o = options[i][a]
        return o[0] + sum(60 * clash(i, a, j, now[j]) for j in rivals[i]) + sum(
            3 * (options[j][now[j]][3:5] != o[3:5]) for j in beside[i])

    now = {i: 0 for i in todo}
    for _ in range(25):
        order, moved = todo[:], 0
        rnd.shuffle(order)
        for i in order:
            best = min(range(len(options[i])), key=lambda a: total(i, a, now))
            if total(i, best, now) < total(i, now[i], now) - 1e-9:
                now[i] = best
                moved += 1
        if not moved:
            break
    touching = sorted({short(i) for i in todo for j in rivals[i] if clash(i, now[i], j, now[j])})
    crossing = [short(i) for i in todo if options[i][now[i]][0] >= 12]
    print(len(todo), "names; touching another:", touching, "| over a track or light:", crossing)
    return [[short(i), round(options[i][now[i]][1], 1), round(options[i][now[i]][2], 1), options[i][now[i]][3], options[i][now[i]][4], st[i]["key"]] for i in todo]


compact = lambda x: json.dumps(x, separators=(",", ":"))
rows = lambda items: "[\n" + ",\n".join(map(compact, items)) + "\n]"
circuit = place([p for s in st for p in s["leds"]], board["tracks"], CIRCUIT_ENDS)
real = place(realmap["leds"], realmap["tracks"], realmap["ends"])
with open("web/names.json", "w", encoding="utf-8", newline="\n") as f:
    f.write('{"ends":%s,\n"circuit":%s,\n"map":%s}\n' % (rows(CIRCUIT_ENDS), rows(circuit), rows(real)))
