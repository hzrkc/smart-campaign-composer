package main

import (
	"log"
	"net/http"
	"time"

	"smartcampaigncomposer/internal/httpapi"
)

func main() {
	server := &http.Server{
		Addr:              ":8080",
		Handler:           httpapi.NewRouter(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("API listening on %s", server.Addr)
	log.Fatal(server.ListenAndServe())
}
