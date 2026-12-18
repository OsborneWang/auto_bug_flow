// Command webproxy serves a frontend dist directory and reverse-proxies API/WS
// requests to the in-container backend. It is intentionally tiny and static.
package main

import (
	"flag"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	listen := flag.String("listen", "0.0.0.0:8000", "listen address")
	dist := flag.String("dist", "/workspace/dist", "frontend dist directory")
	backend := flag.String("backend", "http://127.0.0.1:8001", "backend URL")
	flag.Parse()
	target, err := url.Parse(*backend)
	if err != nil {
		log.Fatalf("bad backend url: %v", err)
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		http.Error(w, "backend unavailable: "+err.Error(), http.StatusBadGateway)
	}
	fsHandler := http.FileServer(http.Dir(*dist))
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if strings.HasPrefix(p, "/admin-api") || strings.HasPrefix(p, "/infra/") || strings.HasPrefix(p, "/actuator") || strings.HasPrefix(p, "/ws") || strings.HasPrefix(p, "/prometheus") {
			proxy.ServeHTTP(w, r)
			return
		}
		// SPA fallback when the requested static file does not exist.
		if p != "/" {
			full := filepath.Join(*dist, filepath.Clean(p))
			if _, err := os.Stat(full); os.IsNotExist(err) {
				http.ServeFile(w, r, filepath.Join(*dist, "index.html"))
				return
			}
		}
		fsHandler.ServeHTTP(w, r)
	})
	log.Printf("webproxy listening %s dist=%s backend=%s", *listen, *dist, *backend)
	if err := http.ListenAndServe(*listen, handler); err != nil {
		log.Fatal(err)
	}
}
