package main

import (
	"encoding/json"
	"fmt"
	"testing"
)

// Views must place every light, because the server only sends numbers. Center
// City leaves out far stations, but still needs a slot for them.
func TestViewsHaveEveryLight(t *testing.T) {
	var board struct {
		Stations []struct {
			Leds [][2]float64 `json:"leds"`
		} `json:"stations"`
	}
	type view struct {
		Leds  [][]float64 `json:"leds"`
		Boxes []struct {
			Leds [][]float64 `json:"leds"`
		} `json:"boxes"`
	}
	var realMap, center view
	for name, into := range map[string]any{"web/board.json": &board, "web/map.json": &realMap, "web/center.json": &center} {
		data, err := webFiles.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, into); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	for i, s := range board.Stations {
		if len(s.Leds) != 2 {
			t.Errorf("station %d has %d lights in board.json, want 2", i, len(s.Leds))
		}
	}
	views := map[string]view{"map.json": realMap, "center.json": center}
	for i, box := range realMap.Boxes {
		views[fmt.Sprintf("map.json box %d", i)] = view{Leds: box.Leds}
	}
	for name, v := range views {
		want := 2 * len(board.Stations)
		if name == "center.json" {
			want = 2 * len(testBoard(t).Stations) // with the trolleys and PATCO
		}
		if got := len(v.Leds); got != want {
			t.Errorf("%s has %d lights, want %d", name, got, want)
		}
		for i, spot := range v.Leds {
			if len(spot) != 2 && (spot != nil || name == "map.json") {
				t.Errorf("%s: light %d has no place", name, i)
			}
		}
	}
}
