package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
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
	No      text `json:"trainno"`
	Lat     text `json:"lat"`
	Lon     text `json:"lon"`
	Source  text `json:"SOURCE"`
	Dest    text `json:"dest"`
	Current text `json:"currentstop"`
	Next    text `json:"nextstop"`
	Late    text `json:"late"`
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

// words evens out the many ways SEPTA spells the same station.
var words = map[string]string{
	"street": "st", "avenue": "av", "ave": "av", "lane": "ln", "junction": "jct", "terminals": "terminal", "h": "hill",
	"station": "", "sta": "", "transit": "", "center": "", "tc": "", "and": "",
}

var punctuation = strings.NewReplacer(".", "", "'", "", "’", "", "-", " ", "&", " ", "/", " ", ",", " ")

func normal(name string) string {
	f := strings.Fields(punctuation.Replace(strings.ToLower(name)))
	if n := len(f); n > 2 && f[n-2] == "t" && f[n-1] == "c" { // "Fern Rock T C"
		f = f[:n-2]
	}
	out := f[:0]
	for _, w := range f {
		if s, ok := words[w]; ok {
			w = s
		}
		if w != "" {
			out = append(out, w)
		}
	}
	return strings.Join(out, " ")
}

// aliases are names that tidying alone cannot match. Both sides are normal().
var aliases = map[string]string{
	"30th st gray":            "gray 30th st",
	"30th st":                 "gray 30th st",
	"9th st":                  "9th st lansdale",
	"airport":                 "airport terminal e f",
	"delaware valley college": "delaware valley university",
	"elm st":                  "norristown elm st",
	"newark":                  "newark de",
	"north broad st":          "north broad",
	"prospect park moore":     "prospect park",
	"temple u":                "temple university",
}

// railStation finds a station by TrainView name, or returns -1.
func (b *Board) railStation(name text) int {
	n := normal(string(name))
	if a, ok := aliases[n]; ok {
		n = a
	}
	if i, ok := b.byNormal[n]; ok {
		return i
	}
	return -1
}

// place picks the station for a train: the one nearest its GPS position,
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
	cur, next := b.railStation(t.Current), b.railStation(t.Next)
	if cur >= 0 && next >= 0 {
		for _, l := range b.Lines {
			from, to := slices.Index(l.Path, cur), slices.Index(l.Path, next)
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

// lineFor picks the line, and so the color, of a train at a station. Where
// lines share tracks it is the line the train is going to, or else the one it
// came from.
func (b *Board) lineFor(at, source, dest int) *Line {
	var first *Line
	for i := range b.Lines {
		l := &b.Lines[i]
		if l.Sys != sysRail || !slices.Contains(l.Path, at) {
			continue
		}
		if l.Key == b.Stations[at].Key {
			return l
		}
		if first == nil {
			first = l
		}
	}
	for _, end := range []int{dest, source} {
		if end < 0 || b.inCore(end) {
			continue
		}
		for i := range b.Lines {
			l := &b.Lines[i]
			if l.Sys == sysRail && slices.Contains(l.Path, at) && slices.Contains(l.Path, end) {
				return l
			}
		}
	}
	return first
}

// toward says whether going between two stations means moving forward along l.
func (b *Board) toward(l *Line, from, to int) (forward, ok bool) {
	if from < 0 || to < 0 || from == to {
		return false, false
	}
	i, j := slices.Index(l.Path, from), slices.Index(l.Path, to)
	switch {
	case i >= 0 && j >= 0:
		return j > i, true
	case i < 0:
		return false, false
	case !b.inCore(from):
		return false, true // the way to any other line is through Center City
	}
	// From Center City to a station on another line: which end does it leave by?
	for k := range b.Lines {
		if o := &b.Lines[k]; slices.Contains(o.Path, to) {
			return o.West == l.West, true
		}
	}
	return false, false
}

// direction works out which way a train is moving along l. SEPTA does not say,
// so this tries the stops, then the destination, then what was seen before.
func (b *Board) direction(l *Line, at int, t Train, before map[string]bool) bool {
	cur, next, dest := b.railStation(t.Current), b.railStation(t.Next), b.railStation(t.Dest)
	if forward, ok := b.toward(l, cur, next); ok {
		return forward
	}
	if cur < 0 && at == l.Path[len(l.Path)-1] {
		return false // waiting at the end of the line, so it can only go in
	}
	if forward, ok := b.toward(l, at, dest); ok {
		return forward
	}
	if forward, ok := before[string(t.No)+" "+l.Name]; ok {
		return forward
	}
	return at == dest // arriving at its last stop
}

// railLights lights every train. It returns directions to remember next time.
func (b *Board) railLights(trains []Train, before map[string]bool) (Lights, map[string]bool) {
	out, seen := Lights{}, map[string]bool{}
	for _, t := range trains {
		at, ok := b.place(t)
		if !ok {
			continue
		}
		l := b.lineFor(at, b.railStation(t.Source), b.railStation(t.Dest))
		if l == nil {
			continue
		}
		forward := b.direction(l, at, t, before)
		seen[string(t.No)+" "+l.Name] = forward
		b.show(out, l, slices.Index(l.Path, at), forward, t.describe())
	}
	return out, seen
}

// describe is the hover text for a train.
func (t Train) describe() string {
	s := "to " + string(t.Dest)
	if t.Dest == "" {
		s = "train"
	}
	late, err := strconv.Atoi(string(t.Late))
	if err != nil || late >= lateUnknown {
		return s
	}
	return s + ", " + lateness(late)
}

// lateUnknown is where SEPTA's codes for an unknown delay begin: 998 and 999.
const lateUnknown = 900

func lateness(minutes int) string {
	if minutes <= 0 {
		return "on time"
	}
	return fmt.Sprintf("%d min late", minutes)
}
