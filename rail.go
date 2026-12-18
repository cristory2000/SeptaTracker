package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

const trainViewURL = "https://www3.septa.org/api/TrainView/index.php"

// maxStationKm drops trains whose GPS is nowhere near the network.
const maxStationKm = 20

// text accepts a JSON string, number or null, because TrainView mixes them.
type text string

func (t *text) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*t = ""
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*t = text(strings.TrimSpace(s))
		return nil
	}
	*t = text(b)
	return nil
}

// Train is one entry from TrainView.
type Train struct {
	Lat     text `json:"lat"`
	Lon     text `json:"lon"`
	Dest    text `json:"dest"`
	Current text `json:"currentstop"`
	Next    text `json:"nextstop"`
	Late    text `json:"late"`
}

// aliases maps TrainView station names to the timetable names on the board.
var aliases = map[string]string{
	"49th Street":           "49th St",
	"Fern Rock T C":         "Fern Rock Transit Center",
	"Gray 30th Street":      "Gray 30th St Station",
	"Holmesburg Jct":        "Holmesburg Junction",
	"Jenkintown Wyncote":    "Jenkintown-Wyncote",
	"Prospect Park - Moore": "Prospect Park",
	"Trenton":               "Trenton Transit Center",
	"Washington Lane":       "Washington Ln",
}

func fetchTrains(ctx context.Context, client *http.Client) ([]Train, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, trainViewURL, nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("TrainView: %s", res.Status)
	}
	var trains []Train
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&trains); err != nil {
		return nil, fmt.Errorf("TrainView: %w", err)
	}
	return trains, nil
}

func (b *Board) railStation(name text) (int, bool) {
	n := string(name)
	if a, ok := aliases[n]; ok {
		n = a
	}
	return b.find(sysRail, n)
}

// place picks the light for a train: the station nearest its GPS position,
// looking only between its current and next stops when both are known. That
// keeps a train off a parallel line, and lets an express move through the
// stations it skips. TrainView's own line name is not used: a through train
// carries the name of the line it will become.
func (b *Board) place(t Train) (int, bool) {
	lat, err1 := strconv.ParseFloat(string(t.Lat), 64)
	lon, err2 := strconv.ParseFloat(string(t.Lon), 64)
	if err1 != nil || err2 != nil {
		return 0, false
	}
	best, bestKm := -1, float64(maxStationKm)
	try := func(i int) {
		s := b.Stations[i]
		if d := km(lat, lon, s.Lat, s.Lon); d < bestKm {
			best, bestKm = i, d
		}
	}
	cur, ok1 := b.railStation(t.Current)
	next, ok2 := b.railStation(t.Next)
	if ok1 && ok2 {
		for _, l := range b.Lines {
			if l.Sys != sysRail {
				continue
			}
			from, to := -1, -1
			for p, i := range l.Path {
				if i == cur {
					from = p
				}
				if i == next {
					to = p
				}
			}
			if from < 0 || to < 0 {
				continue
			}
			for p := min(from, to); p <= max(from, to); p++ {
				try(l.Path[p])
			}
		}
	}
	if best < 0 {
		for i, s := range b.Stations {
			if s.Sys == sysRail {
				try(i)
			}
		}
	}
	return best, best >= 0
}

// describe is the hover text for a train.
func (t Train) describe() string {
	s := "to " + string(t.Dest)
	if t.Dest == "" {
		s = "train"
	}
	late, err := strconv.Atoi(string(t.Late))
	switch {
	case err != nil || late >= 900: // SEPTA uses 998 and 999 for unknown
		return s
	case late <= 0:
		return s + ", on time"
	default:
		return fmt.Sprintf("%s, %d min late", s, late)
	}
}

// railLights maps station index to hover text.
func (b *Board) railLights(trains []Train) map[int]string {
	out := make(map[int]string)
	for _, t := range trains {
		if i, ok := b.place(t); ok {
			addLight(out, i, t.describe())
		}
	}
	return out
}

func addLight(m map[int]string, i int, s string) {
	if old, ok := m[i]; ok {
		if old == s || strings.HasPrefix(old, s+"; ") || strings.HasSuffix(old, "; "+s) || strings.Contains(old, "; "+s+"; ") {
			return
		}
		s = old + "; " + s
	}
	m[i] = s
}
