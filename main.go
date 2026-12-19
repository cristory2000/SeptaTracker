// SeptaTracker shows SEPTA trains as lights on a circuit board in your browser.
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"time"
	_ "time/tzdata" // Windows has no time zone files of its own
)

//go:embed web
var webFiles embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on")
	cache := flag.String("cache", "", "folder for saved timetables (default: your user cache folder)")
	flag.Parse()
	// A soft cap: tidy up more often rather than grow while reading a timetable.
	debug.SetMemoryLimit(20 << 20)
	if err := run(*addr, *cache); err != nil {
		log.Fatal(err)
	}
}

func run(addr, cache string) error {
	if cache == "" {
		dir, err := os.UserCacheDir()
		if err != nil {
			return err
		}
		cache = filepath.Join(dir, "SeptaTracker")
	}
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		return err
	}
	web, err := fs.Sub(webFiles, "web")
	if err != nil {
		return err
	}
	boardData, err := fs.ReadFile(web, "board.json")
	if err != nil {
		return err
	}
	centerData, err := fs.ReadFile(web, "center.json")
	if err != nil {
		return err
	}
	board, err := loadBoard(boardData, centerData)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	client := &http.Client{}
	hub := newHub(board, newLibrary(cache, board, client), client, zone)

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	go hub.run(ctx)

	mux := http.NewServeMux()
	mux.Handle("GET /live", hub)
	mux.Handle("GET /", http.FileServerFS(web))
	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx }, // ends open streams on Ctrl+C
	}
	go func() {
		<-ctx.Done()
		end, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		server.Shutdown(end)
	}()
	log.Printf("SeptaTracker is at http://%s", listener.Addr())
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
