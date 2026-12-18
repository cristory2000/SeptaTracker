package main

import (
	"encoding/json"
	"fmt"
	"math"
)

// System letters used in board.json.
const (
	sysRail = "R"
	sysL    = "L"
	sysB    = "B"
)

// Station is one light on the board.
type Station struct {
	Name string  `json:"name"`
	Sys  string  `json:"sys"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
}

// Line is a path of station indexes.
type Line struct {
	Name string `json:"name"`
	Sys  string `json:"sys"`
	Path []int  `json:"path"`
}

// Board is the part of board.json the server needs. The page reads the rest.
type Board struct {
	Stations []Station      `json:"stations"`
	Lines    []Line         `json:"lines"`
	index    map[string]int // "R:Ardmore" -> station index
}

func loadBoard(data []byte) (*Board, error) {
	var b Board
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, fmt.Errorf("board.json: %w", err)
	}
	b.index = make(map[string]int, len(b.Stations))
	for i, s := range b.Stations {
		b.index[s.Sys+":"+s.Name] = i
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

// km is the approximate distance between two nearby points.
func km(lat1, lon1, lat2, lon2 float64) float64 {
	x := (lon2 - lon1) * 111.32 * math.Cos((lat1+lat2)/2*math.Pi/180)
	y := (lat2 - lat1) * 110.57
	return math.Hypot(x, y)
}
