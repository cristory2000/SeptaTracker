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
	center, err := os.ReadFile("web/center.json")
	if err != nil {
		t.Fatal(err)
	}
	b, err := loadBoard(data, center)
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

func TestStationNames(t *testing.T) {
	b := testBoard(t)
	rail := 0
	for _, s := range b.Stations {
		if s.Sys == sysRail {
			rail++
		}
	}
	if len(b.byNormal) != rail {
		t.Errorf("%d tidied names for %d stations: two are the same", len(b.byNormal), rail)
	}
	for from, to := range aliases {
		if _, ok := b.byNormal[to]; !ok {
			t.Errorf("alias %q leads to unknown station %q", from, to)
		}
	}
	// Spellings seen in live data.
	for spelling, want := range map[text]string{
		"Gray 30th Street": "Gray 30th St Station", "30th Street Gray": "Gray 30th St Station", "Suburban Sta": "Suburban Station",
		"Temple U": "Temple University", "Fern Rock T C": "Fern Rock Transit Center", "Norristown T.C.": "Norristown Transit Center",
		"Norristown": "Norristown Transit Center", "Elm St": "Norristown Elm Street", "Main Street": "Main St", "Claymont": "Claymont Transit Center",
		"Airport Terminal C D": "Airport Terminals C & D", "Airport Terminal E F": "Airport Terminals E & F", "Chelten Avenue": "Chelten Av",
		"Wynnefield Avenue": "Wynnefield Av", "Holmesburg Jct": "Holmesburg Junction", "Jenkintown Wyncote": "Jenkintown-Wyncote",
		"Prospect Park - Moore": "Prospect Park", "Washington Lane": "Washington Ln", "49th Street": "49th St", "Trenton": "Trenton Transit Center",
		"Chestnut H East": "Chestnut Hill East", "Newark": "Newark DE", "Wayne": "Wayne", "Highland Avenue": "Highland Av", "Highland": "Highland",
	} {
		if i := b.railStation(spelling); i < 0 || b.Stations[i].Name != want {
			t.Errorf("%q did not lead to %q", spelling, want)
		}
	}
	if b.railStation("") >= 0 {
		t.Error("a blank name matched a station")
	}
}

// at makes a train standing at a station.
func (b *Board) at(t *testing.T, station, source, current, next, dest string) Train {
	s := b.Stations[mustFind(t, b, sysRail, station)]
	return Train{No: "1", Lat: num(s.Lat), Lon: num(s.Lon), Source: text(source), Current: text(current), Next: text(next), Dest: text(dest)}
}

func TestDirectionAndColor(t *testing.T) {
	b := testBoard(t)
	const with, against = 0, 1 // the station's heading
	for _, c := range []struct {
		station, source, current, next, dest string
		side                                 int
		key                                  string
	}{
		{"Spring Mill", "Marcus Hook", "Spring Mill", "Conshohocken", "Norristown TC", with, "magenta"},
		{"Conshohocken", "Norristown TC", "Conshohocken", "Spring Mill", "Malvern", against, "magenta"},
		{"West Trenton", "West Trenton", "West Trenton", "West Trenton", "Malvern", against, "violet"}, // stops are the same
		{"Trenton Transit Center", "Trenton", "", "Trenton", "Elm St", against, "pink"},                // waiting to leave
		{"Trenton Transit Center", "Temple U", "Trenton", "Trenton", "Trenton", with, "pink"},          // just arrived
		{"Jefferson Station", "Trenton", "Suburban Station", "Jefferson Station", "Elm St", with, "magenta"},
		{"Suburban Station", "Fox Chase", "Jefferson Station", "Suburban Station", "Chestnut H West", against, "red"},
		{"Temple University", "Fox Chase", "Temple University", "Jefferson Station", "Suburban Sta", against, "magenta"},
		{"Gray 30th St Station", "Airport", "Penn Medicine Station", "Gray 30th Street", "Warminster", with, "yellow"},
		{"Gray 30th St Station", "Warminster", "Gray 30th Street", "Penn Medicine Station", "Airport", against, "violet"},
		{"Wayne Junction", "Temple U", "Temple University", "Wayne Junction", "Fox Chase", with, "magenta"},
		{"Jenkintown-Wyncote", "Warminster", "Glenside", "Jenkintown Wyncote", "Airport", against, "yellow"},
		{"Penn Medicine Station", "Newark", "Penn Medicine Station", "Gray 30th Street", "Temple U", against, "magenta"},
		{"Norwood", "Newark", "Norwood", "Penn Medicine Station", "Chestnut H East", against, "magenta"}, // through train
	} {
		lights, _ := b.railLights([]Train{b.at(t, c.station, c.source, c.current, c.next, c.dest)}, nil)
		for i, l := range lights {
			if b.Stations[i/2].Name != c.station || i%2 != c.side || l.Key != c.key {
				t.Errorf("%s to %s: at %s side %d %s, want side %d %s", c.station, c.dest, b.Stations[i/2].Name, i%2, l.Key, c.side, c.key)
			}
		}
		if len(lights) != 1 {
			t.Errorf("%s to %s: %d lights, want 1", c.station, c.dest, len(lights))
		}
	}

	// With nothing else to go on, keep the last known direction.
	lost := b.at(t, "Ardmore", "", "Ardmore", "Ardmore", "")
	out, seen := b.railLights([]Train{b.at(t, "Ardmore", "", "Ardmore", "Haverford", "")}, nil)
	again, _ := b.railLights([]Train{lost}, seen)
	ardmore := 2 * mustFind(t, b, sysRail, "Ardmore")
	if _, ok := out[ardmore]; !ok || again[ardmore] != out[ardmore] {
		t.Error("direction was not remembered")
	}
}

func TestTrainsShareALight(t *testing.T) {
	b := testBoard(t)
	train := b.at(t, "Ardmore", "Temple U", "Ardmore", "Haverford", "Thorndale")
	other := b.at(t, "Ardmore", "Temple U", "Ardmore", "Haverford", "Malvern")
	lights, _ := b.railLights([]Train{train, other}, nil)
	if len(lights) != 1 { // nothing else lights up, or it would look like another train
		t.Errorf("%d lights, want 1", len(lights))
	}
	text := lights[2*mustFind(t, b, sysRail, "Ardmore")].Text
	if !strings.Contains(text, "Thorndale") || !strings.Contains(text, "Malvern") {
		t.Errorf("text %q does not name both trains", text)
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
		"trips.txt": "\ufeffroute_id,service_id,trip_id,trip_headsign\nL1,WK,a,Frankford\nL1,WK,late,Frankford\nB2,WK,b,NRG\nT4,WK,t,13th-Market\n17,WK,bus,Nowhere\n",
		"stops.txt": "stop_id,stop_name\n1,69th St Transit Center\n2,Millbourne\n3,63rd St\n4,Olney Transit Center - B2 & B3\n5,Erie\n6,Woodland Av & 42nd St\n7,40th St Portal\n8,37th-Spruce\n",
		// Out of order on purpose.
		"stop_times.txt":     "trip_id,arrival_time,departure_time,stop_id,stop_sequence\na,08:04:00,08:04:00,3,3\na,08:00:00,08:00:00,1,1\na,08:02:00,08:02:00,2,2\nlate,24:10:00,24:10:00,1,1\nlate,24:20:00,24:20:00,2,2\nb,08:00:00,08:00:00,4,1\nb,08:05:00,08:05:00,5,2\nt,09:00:00,09:00:00,6,1\nt,09:01:00,09:01:00,7,2\nt,09:03:00,09:03:00,8,3\nbus,08:00:00,08:00:00,1,1\n",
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
	tt, err := parseTimetable(testZip(t), b, septaRoutes, "v1")
	if err != nil {
		t.Fatal(err)
	}
	if len(tt.Trips) != 4 {
		t.Fatalf("got %d trips, want 4", len(tt.Trips))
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
		lights := Lights{}
		b.timetableLights(lights, []*Timetable{tt}, nil, now)
		var got []string
		for i, s := range b.Stations {
			if _, ok := lights[2*i]; ok { // these trips all run east or south
				got = append(got, s.Name)
			}
			if _, ok := lights[2*i+1]; ok {
				t.Errorf("%s: %s lit in the wrong direction", c.when, s.Name)
			}
		}
		if strings.Join(got, ",") != c.want {
			t.Errorf("%s: got %q, want %q", c.when, strings.Join(got, ","), c.want)
		}
	}
}

// A trolley that is 2 minutes late is where the timetable had it 2 minutes ago.
func TestTrolleyDelay(t *testing.T) {
	b := testBoard(t)
	tt, err := parseTimetable(testZip(t), b, septaRoutes, "v1")
	if err != nil {
		t.Fatal(err)
	}
	delays := map[string]int{}
	for _, answer := range []string{
		`[]`, // no trolleys on a route
		`{"bus":[{"trip":"t","late":2,"Offset_sec":"125"},{"trip":"x","late":998,"Offset_sec":"0"},{"trip":null,"late":1}]}`,
	} {
		if err := readDelays([]byte(answer), delays); err != nil {
			t.Fatal(err)
		}
	}
	if len(delays) != 1 || delays["t"] != 125 {
		t.Fatalf("delays %v, want only t at 125", delays)
	}
	portal, spruce := 2*mustFind(t, b, sysT, "40th St Portal")+1, 2*mustFind(t, b, sysT, "37th-Spruce")+1 // eastbound
	for _, c := range []struct {
		minute int
		delays map[string]int
		at     int
		text   string
	}{
		{3, nil, spruce, "to 13th-Market, by timetable"},
		{4, delays, portal, "to 13th-Market, 2 min late"},
		{5, nil, -1, ""},
	} {
		lights := Lights{}
		b.timetableLights(lights, []*Timetable{tt}, c.delays, time.Date(2026, 12, 21, 9, c.minute, 0, 0, time.UTC))
		if c.at < 0 {
			if len(lights) != 0 {
				t.Errorf("9:%02d: %v, want nothing", c.minute, lights)
			}
		} else if len(lights) != 1 || lights[c.at].Text != c.text {
			t.Errorf("9:%02d: %v, want %q at %d", c.minute, lights, c.text, c.at)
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
	send := func(rail Lights) update {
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
	if u := send(Lights{1: {Text: "a"}, 2: {Text: "b"}}); len(u.Lights) != 2 {
		t.Errorf("first update: %v", u.Lights)
	}
	u := send(Lights{2: {Text: "b"}, 3: {Text: "c"}})
	if len(u.Lights) != 2 || u.Lights[3] == nil || u.Lights[3].Text != "c" {
		t.Errorf("second update: %v", u.Lights)
	}
	if s, ok := u.Lights[1]; !ok || s != nil {
		t.Errorf("light 1 was not turned off: %v", u.Lights)
	}
	if u := send(Lights{2: {Text: "b"}, 3: {Text: "c"}}); u.Lights != nil {
		t.Errorf("sent an update with no change: %v", u.Lights)
	}
	h.refresh(now.Add(railExpire))
	if len(h.lights) != 0 {
		t.Errorf("old rail lights stayed on: %v", h.lights)
	}
}
