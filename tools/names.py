"""Find a spot for every station name on the circuit and map views.

Reads web/board.json and web/map.json and writes web/names.json. Run it from
the project folder after layout.py or realmap.py:

    python tools/names.py
"""
import json, math, random, re
from collections import defaultdict

W, H = 1920, 1080
load = lambda f: json.load(open(f, encoding="utf-8"))
board, realmap = load("web/board.json"), load("web/map.json")
st, lines = board["stations"], board["lines"]

# End-of-line names on the circuit view: text, position, anchor, color.
CIRCUIT_ENDS = [
    ["Doylestown", 1112, 81, "start", "green"], ["Warminster", 1362, 86, "start", "yellow"], ["West Trenton", 1762, 151, "start", "violet"],
    ["Trenton", 1780, 214, "middle", "pink"], ["Fox Chase", 1390, 280, "start", "magenta"], ["Frankford", 1420, 376, "start", "L"],
    ["Chestnut Hill West", 898, 268, "end", "red"], ["Chestnut Hill East", 1020, 251, "start", "lime"], ["Norristown", 618, 262, "end", "magenta"],
    ["Cynwyd", 838, 472, "end", "lime"], ["Thorndale", 130, 624, "middle", "green"], ["Wawa", 348, 738, "end", "yellow"],
    ["Newark", 203, 1008, "end", "magenta"], ["Airport", 778, 916, "end", "violet"], ["69th St", 668, 659, "end", "L"], ["NRG Station", 1112, 886, "start", "B"],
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


def place(leds, tracks, ends, CHAR=6.3, HALF=5, near=12, signs=None, skip=(), frame=(0, 0, W, H), keep=((1460, 900, W, H), (770, 1020, 1150, H))):
    """CHAR is the average letter width, HALF half the letter height, near the closest a name may be.
    With signs, the road names to avoid, a station whose name has no clear spot goes without one.
    skip lists stations to leave out, frame is where names may go, and keep lists spots to stay out of."""
    rnd = random.Random(1)
    solid = []
    for t in tracks:
        p = [tuple(map(float, q.split())) for q in re.split("[ML]", t["d"]) if q]
        for a, b in zip(p, p[1:]):
            solid += along(a, b, 4)
    rails, lamps = Near(solid), Near([tuple(p) for p in leds if p])
    blocks = []
    for text, x, y, anchor, _ in ends:
        w = len(text) * 9.4
        x -= {"start": 0, "middle": w / 2, "end": w}[anchor]
        blocks += along((x, y - 6), (x + w, y - 6), 4)
    for text, x, y in signs or ():
        blocks += along((x, y - 4), (x + len(text) * 6, y - 4), 4)
    taken = Near(blocks)
    mid = [((leds[2 * i][0] + leds[2 * i + 1][0]) / 2, (leds[2 * i][1] + leds[2 * i + 1][1]) / 2) if leds[2 * i] else None for i in range(len(st))]
    todo, seen = [], []
    for i in range(len(st)):
        n = short(i)
        if st[i]["name"] in ENDS or i in skip or not mid[i] or any(n == m and math.dist(mid[i], mid[j]) < 70 for m, j in seen):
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
            for d in (near, near + 3, near + 7, near + 11):
                for lift in ((0, -6, 6) if angle == 0 else (0, -4, 4)):
                    spots.append((x + c * d - s * lift, y + s * d + c * lift, "start", angle, d))
                    spots.append((x - c * d - s * lift, y - s * d + c * lift, "end", angle, d))
        for d in (near + 2, near + 5, near + 9):
            spots += [(x, y - d, "middle", 0, d), (x, y + d, "middle", 0, d)]
        for px, py, anchor, angle, d in spots:
            c, s = math.cos(math.radians(angle)), math.sin(math.radians(angle))
            a = {"start": 0, "middle": -w / 2, "end": -w}[anchor]
            body = along((px + c * a, py + s * a), (px + c * (a + w), py + s * (a + w)), 4)
            if any(not (frame[0] + 14 < q[0] < frame[2] - 14 and frame[1] + 14 < q[1] < frame[3] - 14) or any(k[0] < q[0] < k[2] and k[1] < q[1] < k[3] for k in keep) for q in body):
                continue
            cost = (0 if angle == 0 else 4) + (d - near) * .6
            for q in body:
                cost += 5 * (rails.closest(q) < HALF + 2.5) + 35 * (lamps.closest(q) < HALF + near - 7) + 40 * (taken.closest(q) < 13)
            out.append((cost, px, py, anchor, angle, body))
        options[i] = sorted(out, key=lambda o: o[0])
        if signs is not None:
            options[i] = [o for o in options[i] if o[0] < 12]
    todo = [i for i in todo if options[i]]

    beside = defaultdict(set)  # neighbors on a line look best set the same way
    for l in lines:
        for a, b in zip(l["path"], l["path"][1:]):
            if options.get(a) and options.get(b):
                beside[a].add(b); beside[b].add(a)
    reach = {i: len(short(i)) * CHAR + 30 for i in todo}
    rivals = {i: [j for j in todo if j != i and math.dist(mid[i], mid[j]) < reach[i] + reach[j]] for i in todo}
    memo = {}

    def clash(i, a, j, b):
        key = (i, a, j, b) if i < j else (j, b, i, a)
        if key not in memo:
            p, q = options[i][a][5], options[j][b][5]
            memo[key] = sum(min(math.dist(u, v) for v in q) < 2 * HALF + (2.5 if near > 10 else 1) for u in p) if any(abs(p[0][k] - q[0][k]) < reach[i] + reach[j] for k in (0, 1)) else 0
        return memo[key]

    def total(i, a, now):
        o = options[i][a]
        return o[0] + sum(60 * clash(i, a, j, now[j]) for j in rivals[i]) + sum(
            3 * (options[j][now[j]][3:5] != o[3:5]) for j in beside[i])

    now = {i: 0 for i in todo}
    while True:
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
        hits = {i: sum(clash(i, now[i], j, now[j]) > 0 for j in rivals[i]) for i in todo}
        if signs is None or not any(hits.values()):
            break
        worst = max(todo, key=lambda i: (hits[i], len(short(i))))
        todo.remove(worst)
        rivals = {i: [j for j in rivals[i] if j != worst] for i in todo}
        beside = defaultdict(set, {i: beside[i] - {worst} for i in todo})
    touching = sorted({short(i) for i in todo for j in rivals[i] if clash(i, now[i], j, now[j])})
    crossing = [short(i) for i in todo if options[i][now[i]][0] >= 12]
    if signs is not None:
        print("no room for:", sorted(short(i) for _, i in seen if i not in todo))
    print(len(todo), "names; touching another:", touching, "| over a track or light:", crossing)
    return [[short(i), round(options[i][now[i]][1], 1), round(options[i][now[i]][2], 1), options[i][now[i]][3], options[i][now[i]][4], st[i]["key"]] for i in todo]


compact = lambda x: json.dumps(x, separators=(",", ":"))
rows = lambda items: "[\n" + ",\n".join(map(compact, items)) + "\n]"
circuit = place([p for s in st for p in s["leds"]], board["tracks"], CIRCUIT_ENDS)
# The map leaves the names of the stations in its boxes to the boxes.
boxes = realmap["boxes"]
real = place(realmap["leds"], realmap["tracks"], realmap["ends"], 5.3, 4.2, 9, realmap["signs"], {i for i in range(len(st)) if any(b["leds"][2 * i] for b in boxes)},
             keep=[(700, 1020, 1220, H), (60, 30, 520, 180)] + [(x - 8, y - 8, x + w + 8, y + h + 8) for x, y, w, h in (b["box"] for b in boxes)])
# Two downtown names that only fit by hand: offset and anchor.
BY_HAND = {"Gray 30th St Station": (-38, -13, "end"), "Penn Medicine Station": (14, 9, "start")}
hand = []
for i, s in enumerate(st):
    if s["name"] in BY_HAND:
        (x, y), (x1, y1), (dx, dy, anchor) = *boxes[0]["leds"][2 * i:2 * i + 2], BY_HAND[s["name"]]
        hand.append((i, [short(i), round((x + x1) / 2 + dx, 1), round((y + y1) / 2 + dy, 1), anchor, 0, s["key"]]))
assert len(hand) == len(BY_HAND)
spoken = [[t, x, y + 6, a, k] for _, (t, x, y, a, _, k) in hand]  # kept clear like the end-of-line names
large = [place(b["leds"], b["tracks"], b["ends"] + (spoken if b is boxes[0] else []), 5.9, 4.8, 11, [], {i for i, _ in hand}, frame=(x - 6, y - 6, x + w + 6, y + h + 6), keep=()) for b in boxes for x, y, w, h in [b["box"]]]
large[0] += [row for _, row in hand]
with open("web/names.json", "w", encoding="utf-8", newline="\n") as f:
    f.write('{"ends":%s,\n"circuit":%s,\n"map":%s,\n"boxes":%s}\n' % (rows(CIRCUIT_ENDS), rows(circuit), rows(real), rows(large)))
