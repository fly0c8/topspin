// Serve shows the web build in a browser on this computer:
//
//	go run ./tools/serve
package main

import (
	"log"
	"net/http"
)

func main() {
	const addr = "localhost:8080"
	log.Printf("Topspin is at http://%s  (Ctrl+C stops it)", addr)
	log.Fatal(http.ListenAndServe(addr, http.FileServer(http.Dir("dist/web"))))
}
