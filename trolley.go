package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
)

const transitViewURL = "https://www3.septa.org/api/TransitView/index.php?route="

// fetchDelays asks how late each trolley is, in seconds by timetable trip. GPS
// does not reach into the tunnel, so the board moves trolleys by the timetable
// and corrects it with these.
func fetchDelays(ctx context.Context, client *http.Client) (map[string]int, error) {
	delays := map[string]int{}
	for _, route := range []string{"T1", "T2", "T3", "T4", "T5"} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, transitViewURL+route, nil)
		if err != nil {
			return nil, err
		}
		res, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		res.Body.Close()
		if err != nil {
			return nil, err
		}
		if res.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("TransitView %s: %s", route, res.Status)
		}
		if err := readDelays(data, delays); err != nil {
			return nil, fmt.Errorf("TransitView %s: %w", route, err)
		}
	}
	return delays, nil
}

// readDelays adds one answer from TransitView to delays.
func readDelays(data []byte, delays map[string]int) error {
	if len(data) > 0 && data[0] == '[' {
		return nil // an empty list: no trolleys on this route now
	}
	var answer struct {
		Bus []struct {
			Trip   text `json:"trip"`
			Late   text `json:"late"`
			Offset text `json:"Offset_sec"`
		} `json:"bus"`
	}
	if err := json.Unmarshal(data, &answer); err != nil {
		return err
	}
	for _, t := range answer.Bus {
		late, err := strconv.Atoi(string(t.Late))
		if err != nil || late >= lateUnknown || t.Trip == "" {
			continue
		}
		seconds, err := strconv.Atoi(string(t.Offset))
		if err != nil {
			seconds = late * 60
		}
		delays[string(t.Trip)] = seconds
	}
	return nil
}
