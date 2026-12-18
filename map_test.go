package main

import (
	"encoding/json"
	"testing"
)

// Both views must place every light, because the server only sends numbers.
func TestViewsHaveEveryLight(t *testing.T) {
	var board struct {
		Stations []struct {
			Leds [][2]float64 `json:"leds"`
		} `json:"stations"`
	}
	var realMap struct {
		Leds [][2]float64 `json:"leds"`
	}
	for name, into := range map[string]any{"web/board.json": &board, "web/map.json": &realMap} {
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
	if got, want := len(realMap.Leds), 2*len(board.Stations); got != want {
		t.Errorf("map.json has %d lights, want %d", got, want)
	}
}
