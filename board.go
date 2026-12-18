package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

// System letters used in board.json.
const (
	sysRail = "R"
	sysL    = "L"
	sysB    = "B"
)

// tailLen is how many dimmer lights follow a train.
const tailLen = 2

// Station is one stop. It has two lights: 2*i runs with the station's heading
// and 2*i+1 against it. The heading is away from Center City on Regional Rail,
// east on the L and south on the B. Inside Center City it is toward Temple.
type Station struct {
	Name string  `json:"name"`
	Sys  string  `json:"sys"`
	Key  string  `json:"key"` // color; "rail" where Regional Rail lines share tracks
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
}

// Line is a path of station indexes. Regional Rail paths cross Center City
// first and then run outward.
type Line struct {
	Name string `json:"name"`
	Sys  string `json:"sys"`
	Key  string `json:"key"`
	West bool   `json:"west"` // leaves Center City from 30th Street, not Temple
	Path []int  `json:"path"`
}

// Board is the part of board.json the server needs. The page reads the rest.
type Board struct {
	Stations []Station `json:"stations"`
	Lines    []Line    `json:"lines"`
	Core     []int     `json:"core"` // 30th Street to Temple, in order
	index    map[string]int
	byNormal map[string]int // Regional Rail only
}

// Light is one lit light. Tail is 0 for the train itself.
type Light struct {
	Key  string `json:"k"`
	Text string `json:"t,omitempty"`
	Tail int    `json:"n,omitempty"`
}

// Lights maps light number to what it shows.
type Lights map[int]Light

func loadBoard(data []byte) (*Board, error) {
	var b Board
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, fmt.Errorf("board.json: %w", err)
	}
	b.index = make(map[string]int, len(b.Stations))
	b.byNormal = make(map[string]int)
	for i, s := range b.Stations {
		b.index[s.Sys+":"+s.Name] = i
		if s.Sys == sysRail {
			b.byNormal[normal(s.Name)] = i
		}
	}
	if len(b.Core) == 0 {
		return nil, errors.New("board.json: no Center City stations")
	}
	for _, l := range b.Lines {
		for _, i := range l.Path {
			if i < 0 || i >= len(b.Stations) {
				return nil, fmt.Errorf("board.json: line %s has bad station %d", l.Name, i)
			}
		}
	}
	return &b, nil
}

func (b *Board) find(sys, name string) (int, bool) {
	i, ok := b.index[sys+":"+name]
	return i, ok
}

// stamp identifies the station numbering, which saved timetables rely on.
func (b *Board) stamp() string {
	var s strings.Builder
	for _, st := range b.Stations {
		s.WriteString(st.Sys + ":" + st.Name + "\n")
	}
	return s.String()
}

func (b *Board) inCore(station int) bool { return slices.Contains(b.Core, station) }

// led is the light for a train at a step of a line. forward means it is
// moving along the path.
func (b *Board) led(l *Line, step int, forward bool) int {
	s := l.Path[step]
	if l.West && b.inCore(s) { // these paths run from Temple to 30th Street
		forward = !forward
	}
	if forward {
		return 2 * s
	}
	return 2*s + 1
}

// show lights a train and its tail. Trains always win over tails.
func (b *Board) show(out Lights, l *Line, step int, forward bool, text string) {
	back := -1
	if !forward {
		back = 1
	}
	head := b.led(l, step, forward)
	if old, ok := out[head]; ok && old.Tail == 0 {
		old.Text = join(old.Text, text)
		out[head] = old
	} else {
		out[head] = Light{Key: l.Key, Text: text}
	}
	for n := 1; n <= tailLen; n++ {
		step += back
		if step < 0 || step >= len(l.Path) {
			return
		}
		i := b.led(l, step, forward)
		if old, ok := out[i]; !ok || old.Tail > n {
			out[i] = Light{Key: l.Key, Tail: n}
		}
	}
}

// join adds s to a "; " list unless it is already there.
func join(list, s string) string {
	if slices.Contains(strings.Split(list, "; "), s) {
		return list
	}
	return list + "; " + s
}

// km is the approximate distance between two nearby points.
func km(lat1, lon1, lat2, lon2 float64) float64 {
	x := (lon2 - lon1) * 111.32 * math.Cos((lat1+lat2)/2*math.Pi/180)
	y := (lat2 - lat1) * 110.57
	return math.Hypot(x, y)
}
