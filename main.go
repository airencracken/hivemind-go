package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/coder/websocket"
	"github.com/marcus/hivemind-go/config"
	"github.com/marcus/hivemind-go/db"
	"github.com/marcus/hivemind-go/handlers"
	"github.com/marcus/hivemind-go/models"
)

func main() {
	cfg := config.Default()

	if port := os.Getenv("PORT"); port != "" {
		cfg.ListenAddr = ":" + port
	}
	if dbPath := os.Getenv("DATABASE_PATH"); dbPath != "" {
		cfg.DatabasePath = dbPath
	}
	if base := os.Getenv("NODE_HTTP_BASE"); base != "" {
		cfg.NodeHTTPBase = base
	}
	if wsBase := os.Getenv("NODE_WS_BASE"); wsBase != "" {
		cfg.NodeWSBase = wsBase
	}

	database, err := db.Open(cfg.DatabasePath)
	if err != nil {
		log.Fatalf("Failed to open database: %v", err)
	}
	defer database.Close()

	nm := models.NewNodeManager(database)

	hub := handlers.NewWSHub(nm, nil, cfg)

	bm := models.NewBlockManager(database, cfg, hub)
	hub.SetBlockManager(bm)

	fm := models.NewFileManager(database, cfg, bm)

	fh := handlers.NewFileHandler(fm, nm, bm, cfg)
	nh := handlers.NewNodeHandler(nm, cfg)
	ah := handlers.NewAjaxHandler(nm, bm, cfg)

	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/file", http.StatusFound)
			return
		}
		http.NotFound(w, r)
	})

	mux.Handle("/static/", http.StripPrefix("/static/", handlers.StaticFileServer()))

	mux.HandleFunc("/node.html", nh.NodeHTML)
	mux.HandleFunc("/node/botjs", nh.BotJS)

	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			log.Printf("websocket upgrade error: %v", err)
			return
		}
		hub.HandleConnection(conn, r.RemoteAddr, r.UserAgent())
	})

	protected := handlers.BasicAuth(cfg.Username, cfg.Password)

	fileMux := http.NewServeMux()
	fileMux.HandleFunc("GET /file", fh.Index)
	fileMux.HandleFunc("POST /file", fh.Create)
	fileMux.HandleFunc("GET /file/{id}/fetch", fh.Fetch)
	fileMux.HandleFunc("GET /file/{id}/detail", fh.Detail)
	fileMux.HandleFunc("GET /file/{id}/retrieve", fh.Retrieve)
	fileMux.HandleFunc("GET /file/{id}/download", fh.Download)
	fileMux.HandleFunc("POST /file/{id}/download_ready", fh.DownloadReady)
	fileMux.HandleFunc("POST /file/{id}/destroy", fh.Destroy)
	mux.Handle("/file", protected(fileMux))
	mux.Handle("/file/", protected(fileMux))

	nodeMux := http.NewServeMux()
	nodeMux.HandleFunc("GET /node/index", nh.Index)
	nodeMux.HandleFunc("POST /node/create", nh.Create)
	mux.Handle("/node/", protected(nodeMux))

	mux.HandleFunc("POST /ajax/register", ah.Register)
	mux.HandleFunc("POST /ajax/block_upload", ah.BlockUpload)
	mux.HandleFunc("POST /ajax/heartbeat", ah.Heartbeat)
	mux.HandleFunc("POST /ajax/check_queue", ah.CheckQueue)

	go fm.ReplicateAll()

	server := &http.Server{
		Addr:    cfg.ListenAddr,
		Handler: mux,
	}

	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		log.Println("Shutting down...")
		server.Close()
	}()

	fmt.Printf("HiveMind Go starting on %s\n", cfg.ListenAddr)
	fmt.Printf("  HTTP Base: %s\n", cfg.NodeHTTPBase)
	fmt.Printf("  WS Base:   %s\n", cfg.NodeWSBase)
	if err := server.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatalf("Server error: %v", err)
	}
}
