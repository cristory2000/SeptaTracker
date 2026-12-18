# SeptaTracker

SEPTA trains as lights on a circuit board, in your browser.

- **Warm white:** Regional Rail, from SEPTA's live TrainView data.
- **Blue and orange:** the L and B, from SEPTA's timetable. SEPTA does not publish live positions for them, so delays and cancellations do not show.

Point at a light for its station and train.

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
- `web/board.json` holds every station, its place on the board and its coordinates.

Run the tests with `go test`.
