package main

import (
	"archive/zip"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

const releasesURL = "https://api.github.com/repos/septadev/GTFS/releases?per_page=8"

// patcoURL is PATCO's own timetable, linked from ridepatco.org/developers.
const patcoURL = "https://rapid.nationalrtap.org/GTFSFileManagement/UserUploadFiles/13562/PATCO_GTFS.zip"

// Timetable routes shown on the board.
var (
	septaRoutes = map[string]string{"L1": sysL, "B1": sysB, "B2": sysB, "B3": sysB,
		"T1": sysT, "T2": sysT, "T3": sysT, "T4": sysT, "T5": sysT}
	patcoRoutes = map[string]string{"2": sysP}
)

// Service says which days a set of trips runs.
type Service struct {
	Days       [7]bool // indexed by time.Weekday
	Start, End string  // YYYYMMDD
	Add, Drop  []string
}

// Trip is one scheduled train. Times are seconds after the service day starts.
type Trip struct {
	ID      string `json:",omitempty"` // trolleys only, to look up delays
	Service string
	Sign    string
	Stops   []int
	Times   []int
}

// Timetable is the small part of a SEPTA GTFS release that the board needs.
type Timetable struct {
	Tag        string
	Start, End string
	Services   map[string]*Service
	Trips      []Trip
}

func (s *Service) runs(day time.Time) bool {
	d := day.Format("20060102")
	if slices.Contains(s.Drop, d) {
		return false
	}
	if slices.Contains(s.Add, d) {
		return true
	}
	return s.Days[day.Weekday()] && s.Start <= d && d <= s.End
}

// pick returns the newest timetable in effect on a day. tables is newest first.
// SEPTA publishes releases before they take effect, so the first may be too new.
func pick(tables []*Timetable, day time.Time) *Timetable {
	d := day.Format("20060102")
	for _, t := range tables {
		if t.Start <= d && d <= t.End {
			return t
		}
	}
	return nil
}

// timetableLights lights the trains due now. delays, in seconds by trip, says how
// far behind the timetable some of them are.
func (b *Board) timetableLights(out Lights, tables []*Timetable, delays map[string]int, now time.Time) {
	for back := 0; back <= 1; back++ { // yesterday's trips can run past midnight
		noon := time.Date(now.Year(), now.Month(), now.Day()-back, 12, 0, 0, 0, now.Location())
		t := pick(tables, noon)
		if t == nil {
			continue
		}
		// GTFS counts from noon minus 12 hours, which matters on clock-change days.
		sec := int(now.Sub(noon.Add(-12 * time.Hour)).Seconds())
		runs := make(map[string]bool, len(t.Services))
		for id, s := range t.Services {
			runs[id] = s.runs(noon)
		}
		for _, trip := range t.Trips {
			last, sec, how := len(trip.Times)-1, sec, "by timetable"
			if late, ok := delays[trip.ID]; ok {
				sec, how = sec-late, lateness(late/60)
			}
			if sec < trip.Times[0] || sec > trip.Times[last]+30 || !runs[trip.Service] {
				continue
			}
			// The light stays at the last station reached.
			i := sort.SearchInts(trip.Times, sec+1) - 1
			if l, forward := b.tripLine(trip); l != nil {
				b.show(out, l, slices.Index(l.Path, trip.Stops[i]), forward, "to "+trip.Sign+", "+how)
			}
		}
	}
}

// tripLine finds the line that holds all of a trip's stops, and its direction.
func (b *Board) tripLine(t Trip) (*Line, bool) {
	for i := range b.Lines {
		l := &b.Lines[i]
		missing := func(s int) bool { return !slices.Contains(l.Path, s) }
		if !slices.ContainsFunc(t.Stops, missing) {
			return l, slices.Index(l.Path, t.Stops[len(t.Stops)-1]) > slices.Index(l.Path, t.Stops[0])
		}
	}
	return nil, false
}

// eachRow streams a CSV file from a zip. get returns "" for a missing column.
func eachRow(z *zip.Reader, name string, fn func(get func(string) string) error) error {
	f, err := z.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.ReuseRecord = true
	r.LazyQuotes = true
	r.FieldsPerRecord = -1
	head, err := r.Read()
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	col := make(map[string]int, len(head))
	for i, h := range head {
		col[strings.TrimSpace(strings.TrimPrefix(h, "\ufeff"))] = i
	}
	var rec []string
	get := func(c string) string {
		if i, ok := col[c]; ok && i < len(rec) {
			return rec[i]
		}
		return ""
	}
	for {
		rec, err = r.Read()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if err := fn(get); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
}

func parseClock(s string) (int, error) {
	p := strings.Split(strings.TrimSpace(s), ":")
	if len(p) != 3 {
		return 0, fmt.Errorf("bad time %q", s)
	}
	t := 0
	for _, x := range p {
		n, err := strconv.Atoi(x)
		if err != nil {
			return 0, fmt.Errorf("bad time %q", s)
		}
		t = t*60 + n
	}
	return t, nil
}

var platform = regexp.MustCompile(` - B\d.*$`) // "Olney Transit Center - B2 & B3"

// parseTimetable reads some routes from a GTFS zip.
func parseTimetable(z *zip.Reader, b *Board, routes map[string]string, tag string) (*Timetable, error) {
	t := &Timetable{Tag: tag, Services: map[string]*Service{}}
	type draft struct {
		sys, service, sign string
		seq                []int
		stops, times       []int
	}
	trips := map[string]*draft{}
	err := eachRow(z, "trips.txt", func(get func(string) string) error {
		if sys, ok := routes[get("route_id")]; ok {
			trips[strings.Clone(get("trip_id"))] = &draft{
				sys: sys, service: strings.Clone(get("service_id")), sign: strings.Clone(get("trip_headsign"))}
			t.Services[strings.Clone(get("service_id"))] = &Service{}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	names := map[string]string{}
	if err := eachRow(z, "stops.txt", func(get func(string) string) error {
		names[strings.Clone(get("stop_id"))] = platform.ReplaceAllString(strings.Clone(get("stop_name")), "")
		return nil
	}); err != nil {
		return nil, err
	}

	unknown := map[string]bool{}
	if err := eachRow(z, "stop_times.txt", func(get func(string) string) error {
		d := trips[get("trip_id")]
		if d == nil {
			return nil
		}
		name := names[get("stop_id")]
		stop, ok := b.find(d.sys, name)
		if !ok && (d.sys == sysT || d.sys == sysP) {
			return nil // the board shows only part of these lines
		}
		if !ok {
			unknown[d.sys+" "+name] = true
			return nil
		}
		clock := get("arrival_time")
		if clock == "" {
			clock = get("departure_time")
		}
		if clock == "" {
			return nil
		}
		at, err := parseClock(clock)
		if err != nil {
			return err
		}
		seq, err := strconv.Atoi(get("stop_sequence"))
		if err != nil {
			return err
		}
		i := sort.SearchInts(d.seq, seq)
		d.seq = slices.Insert(d.seq, i, seq)
		d.stops = slices.Insert(d.stops, i, stop)
		d.times = slices.Insert(d.times, i, at)
		return nil
	}); err != nil {
		return nil, err
	}
	for n := range unknown {
		log.Printf("timetable %s: station %q is not on the board", tag, n)
	}

	weekdays := []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}
	if err := eachRow(z, "calendar.txt", func(get func(string) string) error {
		if s := t.Services[get("service_id")]; s != nil {
			for i, d := range weekdays {
				s.Days[i] = get(d) == "1"
			}
			s.Start, s.End = strings.Clone(get("start_date")), strings.Clone(get("end_date"))
			if t.Start == "" || s.Start < t.Start {
				t.Start = s.Start
			}
			t.End = max(t.End, s.End)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if err := eachRow(z, "calendar_dates.txt", func(get func(string) string) error {
		if s := t.Services[get("service_id")]; s != nil {
			d := strings.Clone(get("date"))
			if get("exception_type") == "1" {
				s.Add = append(s.Add, d)
			} else {
				s.Drop = append(s.Drop, d)
			}
		}
		return nil
	}); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	signs := map[string]string{} // share repeated strings
	for id, d := range trips {
		if len(d.stops) < 2 {
			continue
		}
		if _, ok := signs[d.sign]; !ok {
			signs[d.sign] = d.sign
		}
		if d.sys != sysT {
			id = ""
		}
		t.Trips = append(t.Trips, Trip{id, d.service, signs[d.sign], d.stops, d.times})
	}
	if len(t.Trips) == 0 || t.Start == "" {
		return nil, errors.New("no trips found")
	}
	return t, nil
}

// Library downloads timetables and keeps small copies on disk.
type Library struct {
	dir    string
	board  *Board
	stamp  string // changes with the station list, since copies hold station indexes
	client *http.Client
}

func newLibrary(dir string, b *Board, client *http.Client) *Library {
	return &Library{dir, b, fmt.Sprintf("%08x", crc32.ChecksumIEEE([]byte(b.stamp()))), client}
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9_-]`)

func (l *Library) path(tag string) string {
	return filepath.Join(l.dir, "timetable-"+unsafeName.ReplaceAllString(tag, "_")+"-"+l.stamp+".json")
}

// cached returns the copies on disk, newest first, for use before or without a network.
func (l *Library) cached() []*Timetable {
	files, _ := filepath.Glob(filepath.Join(l.dir, "timetable-*-"+l.stamp+".json"))
	var out []*Timetable
	for _, f := range files {
		if t, err := readTimetable(f); err == nil {
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(a, b *Timetable) int { return strings.Compare(b.Start, a.Start) })
	return out
}

func readTimetable(path string) (*Timetable, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var t Timetable
	if err := json.Unmarshal(data, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

// refresh returns the newest releases back to one already in effect yesterday.
func (l *Library) refresh(ctx context.Context, now time.Time) ([]*Timetable, error) {
	res, err := l.get(ctx, releasesURL)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var releases []struct {
		Tag    string `json:"tag_name"`
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&releases); err != nil {
		return nil, fmt.Errorf("SEPTA releases: %w", err)
	}
	yesterday := now.AddDate(0, 0, -1).Format("20060102")
	var out []*Timetable
	keep := map[string]bool{}
	for _, r := range releases {
		url := ""
		for _, a := range r.Assets {
			if a.Name == "gtfs_public.zip" {
				url = a.URL
			}
		}
		if url == "" {
			continue
		}
		t, err := readTimetable(l.path(r.Tag))
		if err != nil {
			log.Printf("downloading SEPTA timetable %s", r.Tag)
			if t, err = l.download(ctx, r.Tag, url); err != nil {
				return out, fmt.Errorf("timetable %s: %w", r.Tag, err)
			}
		}
		out = append(out, t)
		keep[l.path(r.Tag)] = true
		if t.Start <= yesterday || len(out) == 4 {
			break
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no SEPTA timetable releases found")
	}
	old, _ := filepath.Glob(filepath.Join(l.dir, "timetable-*.json"))
	for _, f := range old {
		if !keep[f] {
			os.Remove(f)
		}
	}
	return out, nil
}

func (l *Library) get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := l.client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("%s: %s", req.URL.Host, res.Status)
	}
	return res, nil
}

// spill copies r to a temporary file, so large zips never sit in memory.
func (l *Library) spill(r io.Reader) (*os.File, int64, error) {
	f, err := os.CreateTemp(l.dir, "download-*.tmp")
	if err != nil {
		return nil, 0, err
	}
	n, err := io.Copy(f, r)
	if err != nil {
		discard(f)
		return nil, 0, err
	}
	return f, n, nil
}

func discard(f *os.File) {
	f.Close()
	os.Remove(f.Name())
}

func (l *Library) download(ctx context.Context, tag, url string) (*Timetable, error) {
	if err := os.MkdirAll(l.dir, 0o755); err != nil {
		return nil, err
	}
	res, err := l.get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	outer, size, err := l.spill(res.Body)
	if err != nil {
		return nil, err
	}
	defer discard(outer)
	oz, err := zip.NewReader(outer, size)
	if err != nil {
		return nil, err
	}
	bus, err := oz.Open("google_bus.zip") // also holds the metro lines
	if err != nil {
		return nil, err
	}
	defer bus.Close()
	inner, size, err := l.spill(bus)
	if err != nil {
		return nil, err
	}
	defer discard(inner)
	iz, err := zip.NewReader(inner, size)
	if err != nil {
		return nil, err
	}
	t, err := parseTimetable(iz, l.board, septaRoutes, tag)
	if err != nil {
		return nil, err
	}
	return t, t.save(l.path(tag))
}

func (t *Timetable) save(path string) error {
	data, err := json.Marshal(t)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", data, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// patco returns PATCO's timetable, or the copy on disk if it can't be fetched.
func (l *Library) patco(ctx context.Context) (*Timetable, error) {
	path := filepath.Join(l.dir, "patco-"+l.stamp+".json")
	t, err := l.downloadPatco(ctx)
	if err != nil {
		if old, oldErr := readTimetable(path); oldErr == nil {
			return old, err
		}
		return nil, err
	}
	return t, t.save(path)
}

func (l *Library) downloadPatco(ctx context.Context) (*Timetable, error) {
	if err := os.MkdirAll(l.dir, 0o755); err != nil {
		return nil, err
	}
	res, err := l.get(ctx, patcoURL)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	f, size, err := l.spill(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	defer discard(f)
	z, err := zip.NewReader(f, size)
	if err != nil {
		return nil, err
	}
	return parseTimetable(z, l.board, patcoRoutes, "PATCO")
}
