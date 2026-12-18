package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func testBoard(t *testing.T) *Board {
	t.Helper()
	data, err := os.ReadFile("web/board.json")
	if err != nil {
		t.Fatal(err)
	}
	b, err := loadBoard(data)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mustFind(t *testing.T, b *Board, sys, name string) int {
	t.Helper()
	i, ok := b.find(sys, name)
	if !ok {
		t.Fatalf("no station %s %q", sys, name)
	}
	return i
}

func TestAliasesAreOnTheBoard(t *testing.T) {
	b := testBoard(t)
	for from := range aliases {
		if _, ok := b.railStation(text(from)); !ok {
			t.Errorf("alias %q does not lead to a station", from)
		}
	}
}

func TestPlace(t *testing.T) {
	b := testBoard(t)
	tests := []struct{ name, json, want string }{
		{"at its stop, though its line name is for another branch",
			`{"lat":"39.889626","lon":"-75.306190","line":"Chestnut Hill East","currentstop":"Norwood","nextstop":"Penn Medicine Station","late":17}`, ""},
		{"blank stops fall back to GPS",
			`{"lat":"40.071456","lon":"-75.303635","currentstop":"","nextstop":""}`, "Conshohocken"},
		{"number instead of string",
			`{"lat":40.071456,"lon":-75.303635,"currentstop":"Conshohocken","nextstop":"Spring Mill"}`, "Conshohocken"},
	}
	for _, tt := range tests {
		var tr Train
		if err := json.Unmarshal([]byte(tt.json), &tr); err != nil {
			t.Fatal(err)
		}
		i, ok := b.place(tr)
		if !ok {
			t.Errorf("%s: not placed", tt.name)
			continue
		}
		if got := b.Stations[i].Name; tt.want != "" && got != tt.want {
			t.Errorf("%s: at %q, want %q", tt.name, got, tt.want)
		}
	}

	// An express shows at a station it passes without stopping.
	mid := b.Stations[mustFind(t, b, sysRail, "Sharon Hill")]
	tr := Train{Current: "Norwood", Next: "Penn Medicine Station", Lat: num(mid.Lat), Lon: num(mid.Lon)}
	if i, ok := b.place(tr); !ok || b.Stations[i].Name != "Sharon Hill" {
		t.Errorf("express not shown at the station it is passing")
	}
	for _, bad := range []Train{{}, {Lat: "0", Lon: "0"}} {
		if _, ok := b.place(bad); ok {
			t.Errorf("placed a train with no position: %+v", bad)
		}
	}
}

func num(f float64) text {
	b, _ := json.Marshal(f)
	return text(b)
}

func TestDescribe(t *testing.T) {
	for _, tt := range []struct {
		tr   Train
		want string
	}{
		{Train{Dest: "Malvern", Late: "2"}, "to Malvern, 2 min late"},
		{Train{Dest: "Malvern", Late: "0"}, "to Malvern, on time"},
		{Train{Dest: "Malvern", Late: "999"}, "to Malvern"},
		{Train{}, "train"},
	} {
		if got := tt.tr.describe(); got != tt.want {
			t.Errorf("got %q, want %q", got, tt.want)
		}
	}
}

func testZip(t *testing.T) *zip.Reader {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, body := range map[string]string{
		"trips.txt": "\ufeffroute_id,service_id,trip_id,trip_headsign\nL1,WK,a,Frankford\nL1,WK,late,Frankford\nB2,WK,b,NRG\n17,WK,bus,Nowhere\n",
		"stops.txt": "stop_id,stop_name\n1,69th St Transit Center\n2,Millbourne\n3,63rd St\n4,Olney Transit Center - B2 & B3\n5,Erie\n",
		// Out of order on purpose.
		"stop_times.txt":     "trip_id,arrival_time,departure_time,stop_id,stop_sequence\na,08:04:00,08:04:00,3,3\na,08:00:00,08:00:00,1,1\na,08:02:00,08:02:00,2,2\nlate,24:10:00,24:10:00,1,1\nlate,24:20:00,24:20:00,2,2\nb,08:00:00,08:00:00,4,1\nb,08:05:00,08:05:00,5,2\nbus,08:00:00,08:00:00,1,1\n",
		"calendar.txt":       "service_id,monday,tuesday,wednesday,thursday,friday,saturday,sunday,start_date,end_date\nWK,1,1,1,1,1,0,0,20261220,20270220\n",
		"calendar_dates.txt": "service_id,date,exception_type\nWK,20261225,2\n",
	} {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return z
}

func TestTimetable(t *testing.T) {
	b := testBoard(t)
	tt, err := parseTimetable(testZip(t), b, "v1")
	if err != nil {
		t.Fatal(err)
	}
	if len(tt.Trips) != 3 {
		t.Fatalf("got %d trips, want 3", len(tt.Trips))
	}
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		when string
		want string // station names, joined
	}{
		{"2026-12-21 08:00:00", "69th St Transit Center,Olney Transit Center"},
		{"2026-12-21 08:03:59", "Millbourne,Olney Transit Center"},
		{"2026-12-21 08:04:00", "63rd St,Olney Transit Center"},
		{"2026-12-21 07:59:59", ""},
		{"2026-12-21 08:10:00", ""},
		{"2026-12-22 00:15:00", "69th St Transit Center"}, // Monday's train, after midnight
		{"2026-12-26 00:15:00", ""},                       // Friday was a holiday
		{"2026-12-25 08:00:00", ""},
		{"2026-12-19 08:00:00", ""}, // timetable has not started
	} {
		now, err := time.ParseInLocation(time.DateTime, c.when, zone)
		if err != nil {
			t.Fatal(err)
		}
		lights := timetableLights([]*Timetable{tt}, now)
		var got []string
		for i, s := range b.Stations {
			if _, ok := lights[i]; ok {
				got = append(got, s.Name)
			}
		}
		if strings.Join(got, ",") != c.want {
			t.Errorf("%s: got %q, want %q", c.when, strings.Join(got, ","), c.want)
		}
	}
}

func TestPickSkipsReleaseNotYetInEffect(t *testing.T) {
	next := &Timetable{Tag: "next", Start: "20261220", End: "20270220"}
	now := &Timetable{Tag: "now", Start: "20261101", End: "20270101"}
	tables := []*Timetable{next, now}
	for day, want := range map[string]*Timetable{"2026-12-18": now, "2026-12-20": next, "2028-01-01": nil} {
		d, err := time.Parse(time.DateOnly, day)
		if err != nil {
			t.Fatal(err)
		}
		if got := pick(tables, d); got != want {
			t.Errorf("%s: got %v, want %v", day, got, want)
		}
	}
}

func TestRefreshSendsOnlyChanges(t *testing.T) {
	h := newHub(testBoard(t), nil, nil, time.UTC)
	c := make(chan []byte, 4)
	h.clients[c] = true
	now := time.Now()
	send := func(rail map[int]string) update {
		t.Helper()
		h.rail, h.railAt = rail, now
		h.refresh(now)
		var u update
		select {
		case m := <-c:
			if err := json.Unmarshal(m, &u); err != nil {
				t.Fatal(err)
			}
		default:
		}
		return u
	}
	if u := send(map[int]string{1: "a", 2: "b"}); len(u.Lights) != 2 {
		t.Errorf("first update: %v", u.Lights)
	}
	u := send(map[int]string{2: "b", 3: "c"})
	if len(u.Lights) != 2 || u.Lights[3] != "c" {
		t.Errorf("second update: %v", u.Lights)
	}
	if s, ok := u.Lights[1]; !ok || s != "" {
		t.Errorf("light 1 was not turned off: %v", u.Lights)
	}
	if u := send(map[int]string{2: "b", 3: "c"}); u.Lights != nil {
		t.Errorf("sent an update with no change: %v", u.Lights)
	}
	h.refresh(now.Add(railExpire))
	if len(h.lights) != 0 {
		t.Errorf("old rail lights stayed on: %v", h.lights)
	}
}
