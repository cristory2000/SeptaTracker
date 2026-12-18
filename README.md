# SeptaTracker

SEPTA trains as lights on a circuit board, in your browser.

- **Regional Rail:** live trains from SEPTA's TrainView, in a color for each line. Lines on opposite sides of the city share colors, and tracks used by several lines are gold.
- **L (blue) and B (orange):** trains due by SEPTA's timetable. SEPTA does not publish live positions for them, so delays and cancellations do not show.

Every line has two tracks, one for each direction, and trains keep right. Each train is a bright light with a short tail behind it. Point at a light for its station, direction and train.

## Two views

Switch with the buttons at the bottom. The page remembers your choice, or add `#circuit` or `#map` to the address to pick one.

- **Circuit:** 45-degree tracks like a circuit board. Rivers, roads and towns are placed by hand.
- **Map:** real routes, rivers and highways. The middle is magnified and the whole map is about 20% wider than true, so the lights fit. A few stations are moved along their track.

## Run it

You need Go 1.24 or newer.

```
go build
.\septatracker.exe
```

Then open http://127.0.0.1:8080 and press F11 for full screen. Press Ctrl+C in the terminal to stop.

The first run downloads SEPTA's timetable and saves a small copy in your user cache folder, so the L and B take a little longer to light up.

| Option | Default | Meaning |
| --- | --- | --- |
| `-addr` | `127.0.0.1:8080` | Address to listen on |
| `-cache` | user cache folder | Where timetables are saved |

## How it works

One Go program using only the standard library. The page is built into it.

- `rail.go` asks TrainView every 30 seconds, but only while the page is open.
- `timetable.go` picks the SEPTA timetable in effect today and checks for new ones twice a day.
- `hub.go` works out which lights are on and sends the page only what changed.
- `rail.go` also works out each train's line and direction, which TrainView does not give.
- `web/board.json` holds every station and line, and the circuit view. `web/map.json` holds the map view.
- `tools/layout.py` sets the circuit view's routes and the colors, and rewrites `web/board.json`.
- `tools/realmap.py` builds `web/map.json` from SEPTA and US Census Bureau files.

You only need the tools, and Python, to change the board.

Run the tests with `go test`.
