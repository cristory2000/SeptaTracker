package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"runtime/debug"
	"time"
)

const (
	tick       = 5 * time.Second  // how often timetable lights are worked out
	railEvery  = 30 * time.Second // how often TrainView is asked
	railStale  = 3 * time.Minute  // when the page says the data is old
	railExpire = 10 * time.Minute // when old Regional Rail lights go out

	delaysEvery  = time.Minute      // how often SEPTA is asked how late the trolleys are
	delaysExpire = 10 * time.Minute // when old trolley delays are dropped
)

// update is one message to the page. A null light is off.
type update struct {
	Reset  bool           `json:"reset,omitempty"`
	Lights map[int]*Light `json:"lights"`
	Note   string         `json:"note"`
}

// Hub owns the board state. Only run touches its fields, so there are no locks.
type Hub struct {
	board  *Board
	lib    *Library
	client *http.Client
	zone   *time.Location

	join, leave chan chan []byte

	clients map[chan []byte]bool
	lights  Lights
	note    string

	tables      []*Timetable
	tableFailed bool
	rail        Lights
	railWays    map[string]bool // last known direction of each train
	railAt      time.Time       // last good answer
	railAsked   time.Time
	railBusy    bool

	patco       []*Timetable // one at most
	delays      map[string]int
	delaysAt    time.Time
	delaysAsked time.Time
	delaysBusy  bool
}

func newHub(b *Board, lib *Library, client *http.Client, zone *time.Location) *Hub {
	return &Hub{board: b, lib: lib, client: client, zone: zone,
		join: make(chan chan []byte), leave: make(chan chan []byte),
		clients: map[chan []byte]bool{}, lights: Lights{}}
}

func (h *Hub) run(ctx context.Context) {
	type railResult struct {
		trains []Train
		err    error
	}
	railDone := make(chan railResult, 1)
	delaysDone := make(chan map[string]int, 1) // nil if SEPTA did not answer
	patco := make(chan *Timetable)
	tables := make(chan []*Timetable)
	tableErr := make(chan error)
	go h.keepTimetables(ctx, tables, patco, tableErr)

	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case c := <-h.join:
			h.clients[c] = true
			h.refresh(time.Now())
			c <- encode(update{Reset: true, Lights: changes(nil, h.lights), Note: h.note})
		case c := <-h.leave:
			delete(h.clients, c)
		case r := <-railDone:
			h.railBusy = false
			if r.err != nil {
				log.Printf("Regional Rail: %v", r.err)
			} else {
				h.rail, h.railWays = h.board.railLights(r.trains, h.railWays)
				h.railAt = time.Now()
			}
		case d := <-delaysDone:
			h.delaysBusy = false
			if d != nil {
				h.delays, h.delaysAt = d, time.Now()
			}
		case t := <-patco:
			h.patco = []*Timetable{t}
		case t := <-tables:
			h.tables, h.tableFailed = t, false
		case <-tableErr:
			h.tableFailed = true
		case <-ticker.C:
		}
		if len(h.clients) == 0 {
			continue // nobody is looking, so do nothing
		}
		now := time.Now()
		if !h.railBusy && now.Sub(h.railAsked) >= railEvery {
			h.railBusy, h.railAsked = true, now
			go func() {
				ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
				defer cancel()
				trains, err := fetchTrains(ctx, h.client)
				railDone <- railResult{trains, err}
			}()
		}
		if !h.delaysBusy && now.Sub(h.delaysAsked) >= delaysEvery {
			h.delaysBusy, h.delaysAsked = true, now
			go func() {
				ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
				defer cancel()
				d, err := fetchDelays(ctx, h.client)
				if err != nil {
					log.Printf("trolleys: %v", err)
				}
				delaysDone <- d
			}()
		}
		h.refresh(now)
	}
}

// refresh works out the lights and sends only what changed.
func (h *Hub) refresh(now time.Time) {
	next, delays := Lights{}, h.delays
	if now.Sub(h.delaysAt) >= delaysExpire {
		delays = nil
	}
	h.board.timetableLights(next, h.tables, delays, now.In(h.zone))
	h.board.timetableLights(next, h.patco, nil, now.In(h.zone))
	if now.Sub(h.railAt) < railExpire {
		for i, s := range h.rail {
			next[i] = s
		}
	}
	diff := changes(h.lights, next)
	note := h.makeNote(now)
	if len(diff) == 0 && note == h.note {
		return
	}
	h.lights, h.note = next, note
	msg := encode(update{Lights: diff, Note: note})
	for c := range h.clients {
		select {
		case c <- msg:
		default: // too slow: drop it, and the page reconnects for a fresh copy
			delete(h.clients, c)
			close(c)
		}
	}
}

// changes lists the lights that differ, with nil for those that went out.
func changes(old, next Lights) map[int]*Light {
	diff := map[int]*Light{}
	for i, l := range next {
		if was, ok := old[i]; !ok || was != l {
			diff[i] = &l
		}
	}
	for i := range old {
		if _, ok := next[i]; !ok {
			diff[i] = nil
		}
	}
	return diff
}

// makeNote is the line under the board. It is empty when all is well.
func (h *Hub) makeNote(now time.Time) string {
	switch {
	case !h.railAt.IsZero() && now.Sub(h.railAt) >= railStale:
		return fmt.Sprintf("Regional Rail data is %d min old", int(now.Sub(h.railAt).Minutes()))
	case h.railAt.IsZero() && !h.railBusy && !h.railAsked.IsZero():
		return "Can't reach SEPTA for Regional Rail"
	case len(h.tables) == 0 && h.tableFailed:
		return "Can't get the subway timetable"
	case len(h.tables) == 0:
		return "Getting the subway timetable"
	case pick(h.tables, now.In(h.zone)) == nil:
		return "No subway timetable for today"
	}
	return ""
}

// keepTimetables loads what is on disk, then checks for new releases twice a day.
func (h *Hub) keepTimetables(ctx context.Context, out chan<- []*Timetable, patco chan<- *Timetable, failed chan<- error) {
	if t := h.lib.cached(); len(t) > 0 {
		select {
		case out <- t:
		case <-ctx.Done():
			return
		}
	}
	for {
		wait := 12 * time.Hour
		work, cancel := context.WithTimeout(ctx, 10*time.Minute)
		t, err := h.lib.refresh(work, time.Now().In(h.zone))
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("timetable: %v", err)
			wait = 15 * time.Minute
			select {
			case failed <- err:
			case <-ctx.Done():
				return
			}
		} else {
			select {
			case out <- t:
			case <-ctx.Done():
				return
			}
		}
		// Only the Center City view shows PATCO, so a problem here is not worth a note.
		work, cancel = context.WithTimeout(ctx, time.Minute)
		p, err := h.lib.patco(work)
		cancel()
		if err != nil {
			log.Printf("PATCO timetable: %v", err)
		}
		if p != nil {
			select {
			case patco <- p:
			case <-ctx.Done():
				return
			}
		}
		debug.FreeOSMemory() // hand back what reading a release used
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return
		}
	}
}

func encode(u update) []byte {
	data, err := json.Marshal(u)
	if err != nil {
		panic(err) // plain strings and numbers, so this cannot fail
	}
	return data
}

// ServeHTTP streams updates to one page as Server-Sent Events.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	ctx := r.Context()
	c := make(chan []byte, 16)
	select {
	case h.join <- c:
	case <-ctx.Done():
		return
	}
	defer func() {
		// The hub may have stopped, so do not wait for it forever.
		select {
		case h.leave <- c:
		case <-time.After(time.Second):
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-c:
			if !ok {
				return
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", msg); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
