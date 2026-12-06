// Command server is the Atlas Engine: it does all the computation and
// serves the web frontend. Nothing is written to disk; the cache is memory
// only and starts cold.
//
// The command-line tool (cli/ in this repository) starts it on a port of the
// system's choosing and reads the address from the log:
//
//	server -addr 127.0.0.1:0 -exit-with-stdin
package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"planet/internal/api"
	"planet/internal/pipeline"
	"planet/internal/stages"
	"planet/internal/stages/biomes"
	"planet/internal/stages/habitability"
	"planet/internal/web"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address; port 0 takes a free one, and the log line \"listening on\" says which")
	cacheMB := flag.Int64("cache-mb", 2048, "in-memory cache budget in MB")
	jobs := flag.Int("jobs", 2, "pipelines that may run at once; the rest queue")
	static := flag.String("static", "", "serve the frontend from this directory instead of the embedded build")
	biomeFile := flag.String("biomes", "", "biome table JSON to use instead of the built-in one")
	habitabilityFile := flag.String("habitability", "", "habitability settings JSON to use instead of the built-in one")
	maxUploadMB := flag.Int64("max-upload-mb", 100, "largest .planet file accepted by import, in MB")
	origins := flag.String("allow-origin", "", "comma-separated extra origins allowed to open the WebSocket (e.g. localhost:5173)")
	publicURL := flag.String("public-url", "", "the site's address from outside (e.g. https://planet.example.org), for the picture a shared link shows; taken from each request when empty")
	exitWithStdin := flag.Bool("exit-with-stdin", false, "stop when standard input closes: a program that started the server takes it along when it ends, however it ends")
	flag.Parse()

	logger := log.New(os.Stderr, "", log.LstdFlags)
	if *biomeFile != "" {
		raw, err := os.ReadFile(*biomeFile)
		if err != nil {
			logger.Fatalf("biome table: %v", err)
		}
		if err := biomes.SetDefaultTable(raw); err != nil {
			logger.Fatalf("biome table %s: %v", *biomeFile, err)
		}
		logger.Printf("using biome table %s", *biomeFile)
	}
	if *habitabilityFile != "" {
		raw, err := os.ReadFile(*habitabilityFile)
		if err != nil {
			logger.Fatalf("habitability settings: %v", err)
		}
		if err := habitability.SetDefaultConfig(raw); err != nil {
			logger.Fatalf("%s: %v", *habitabilityFile, err)
		}
		logger.Printf("using habitability settings %s", *habitabilityFile)
	}

	var files fs.FS
	switch {
	case *static != "":
		files = os.DirFS(*static)
		logger.Printf("serving frontend from %s", *static)
	case web.FS() != nil:
		files = web.FS()
		logger.Printf("serving embedded frontend")
	default:
		logger.Printf("no frontend embedded: API only (build with -tags embed, or pass -static ../frontend/dist)")
	}

	runner := pipeline.NewRunner(stages.New(), pipeline.NewCache(*cacheMB<<20), *jobs, logger)
	srv := api.New(runner, files, logger)
	srv.MaxUpload = *maxUploadMB << 20
	srv.PublicURL = *publicURL
	for _, o := range strings.Split(*origins, ",") {
		if o = strings.TrimSpace(o); o != "" {
			srv.OriginPatterns = append(srv.OriginPatterns, o)
		}
	}

	// Listening comes first, so the address in the log is the one that was
	// bound: with port 0 that is the only way to learn it.
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		logger.Fatal(err)
	}
	httpSrv := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *exitWithStdin {
		go func() {
			io.Copy(io.Discard, os.Stdin)
			stop()
		}()
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		httpSrv.Shutdown(shutdown)
	}()
	logger.Printf("listening on %s (cache %d MB, %d concurrent jobs)", ln.Addr(), *cacheMB, *jobs)
	if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Fatal(err)
	}
}
