# SeptaTracker

SEPTA trains as lights on a circuit board, in your browser.

- **Regional Rail:** live trains from SEPTA's TrainView, in a color for each line. Lines on opposite sides of the city share colors, and tracks used by several lines are gold. None are blue or orange, which SEPTA uses for the subways.
- **Market-Frankford Line (blue) and Broad Street Line (orange):** trains due by SEPTA's timetable. SEPTA does not publish live positions for them, so delays and cancellations do not show.
- **Trolleys T1 to T5:** only in the Center City view. GPS does not reach into their tunnel, so they run by the timetable, corrected by the delay SEPTA reports for each trolley. A trolley with no reported delay is shown on schedule.
- **PATCO:** only in the Center City view, by PATCO's timetable.

Every line has two tracks, one for each direction, and trains keep right. Each train is a bright light with a streak fading out behind it, so the bright end is the front. With a mouse, point at a light for its destination and any delay.

## Five views

Switch with the buttons at the bottom. The page remembers your choice, or add `#circuit`, `#green`, `#map`, `#center` or `#metal` to the address to pick one.

- **Circuit:** 45-degree tracks like a circuit board. Rivers and roads are placed by hand.
- **Green board:** the circuit view as a printed circuit board. Its small display cycles through the Regional Rail trains and circles each one on the board.
- **Map:** real routes on a colored map with counties, parks, water and roads. It is flat and true to scale, with a box that shows Center City about three times larger, and one for the Delaware end of the Newark line, which runs off the bottom. A few stations are moved along their track to fit, and those without room for a name go without one.
- **Center City:** a slice of the city at night, with the tunnels in the earth below. Routes, streets and rivers are real. Depths are stretched to keep the lines apart (the trolleys really run beside the Market-Frankford Line, not above it), and most buildings are made up. Trains are drawn as cars: three with a wire arm for Regional Rail, two for the Market-Frankford Line, Broad Street Line and PATCO, and one with a pole for a trolley. Only trains in this area show.
- **Brushed metal:** a steel plate in a walnut frame, with two LEDs at every station and thin engraved lines.

Every view has a night mode. At sunset in Philadelphia the board fades until it is barely visible behind the trains, and it returns at sunrise. To override that, move the mouse and click the Night button, or press N; do it again to go back to auto.

## Run it

You need Go 1.24 or newer.

```
go build
.\septatracker.exe
```

Then open http://127.0.0.1:8080 and press F11 for full screen. Press Ctrl+C in the terminal to stop.

The first run downloads the SEPTA and PATCO timetables and saves small copies in your user cache folder, so the trains that follow them take a little longer to light up.

| Option | Default | Meaning |
| --- | --- | --- |
| `-addr` | `127.0.0.1:8080` | Address to listen on |
| `-cache` | user cache folder | Where timetables are saved |

## How it works

One Go program using only the standard library. The page is built into it.

- `rail.go` asks TrainView every 30 seconds, but only while the page is open.
- `trolley.go` asks SEPTA's TransitView once a minute how late the trolleys are, also only while the page is open.
- `timetable.go` picks the SEPTA timetable in effect today, reads PATCO's, and checks for new ones twice a day.
- `hub.go` works out which lights are on and sends the page only what changed.
- `rail.go` also works out each train's line and direction, which TrainView does not give.
- `web/board.json` holds every station and line, and the circuit view. `web/map.json` holds the map view, and `web/center.json` holds Center City, including the trolley and PATCO stations. `web/names.json` holds the station names for the circuit, green board and map views.
- `tools/layout.py` sets the circuit view's routes and the colors, and rewrites `web/board.json`.
- `tools/realmap.py` builds `web/map.json` and `web/center.json` from SEPTA, PATCO and US Census Bureau files.
- `tools/names.py` finds room for the station names. Run it after either of the others.

You only need the tools, and Python, to change the board.

Run the tests with `go test`.
