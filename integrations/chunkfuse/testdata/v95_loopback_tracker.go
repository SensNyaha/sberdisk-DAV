// v95_loopback_tracker is a minimal localhost-only HTTP tracker fixture.
// It is not a BitTorrent client and cannot reach external peers.
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:17696", "loopback TCP address")
	seederPort := flag.Int("seeder-port", 51431, "local seeder incoming TCP port")
	seedIP := flag.String("peer-ip", "127.0.0.1", "local private IPv4 address of seeder")
	webSeedRoot := flag.String("webseed-root", "", "optional absolute test fixture directory, served only on loopback")
	flag.Parse()
	host, _, err := net.SplitHostPort(*listen)
	if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() ||
		*seederPort < 1024 || *seederPort > 65535 {
		log.Fatal("only localhost tracker allowed")
	}
	localPeer := net.ParseIP(*seedIP)
	if localPeer == nil || localPeer.To4() == nil ||
		!(localPeer.IsLoopback() || localPeer.IsPrivate()) {
		log.Fatal("peer IP must be loopback or private IPv4")
	}
	if *webSeedRoot != "" {
		stat, err := os.Stat(*webSeedRoot)
		if err != nil || !filepath.IsAbs(*webSeedRoot) || !stat.IsDir() {
			log.Fatal("webseed root must be an existing absolute directory")
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.HandleFunc("/announce", func(w http.ResponseWriter, r *http.Request) {
		addr, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || net.ParseIP(addr) == nil || !net.ParseIP(addr).IsLoopback() {
			http.Error(w, "loopback only", 403)
			return
		}
		if r.URL.Query().Get("info_hash") == "" || r.URL.Query().Get("peer_id") == "" {
			http.Error(w, "missing torrent metadata", 400)
			return
		}
		log.Printf("V95_LOCAL_TRACKER_ANNOUNCE peer_port=%s left=%s", r.URL.Query().Get("port"), r.URL.Query().Get("left"))
		peer := append(append([]byte(nil), localPeer.To4()...), byte(*seederPort>>8), byte(*seederPort))
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("Cache-Control", "no-store")
		// Single compact peer. Interval 1 sec so the downloader finds the
		// local source even if its first announce precedes seeder verification.
		body := append([]byte("d8:intervali1e5:peers6:"), peer...)
		body = append(body, 'e')
		_, _ = w.Write(body)
	})
	if *webSeedRoot != "" {
		serveFiles := http.FileServer(http.Dir(*webSeedRoot))
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			addr, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil || net.ParseIP(addr) == nil || !net.ParseIP(addr).IsLoopback() {
				http.Error(w, "loopback only", 403)
				return
			}
			log.Printf("V95_LOCAL_WEBSEED_GET range_present=%t", r.Header.Get("Range") != "")
			serveFiles.ServeHTTP(w, r)
		})
	}
	server := &http.Server{Addr: *listen, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Printf("V95_LOOPBACK_TRACKER_READY %s seed_port=%s", *listen, strconv.Itoa(*seederPort))
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(fmt.Errorf("tracker listen: %w", err))
	}
}
