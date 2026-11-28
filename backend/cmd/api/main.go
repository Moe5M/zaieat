package main

import (
	"log"
	"net/http"
	"os"

	"github.com/saleh/scrap-platform/backend/internal/httpapi"
	"github.com/saleh/scrap-platform/backend/internal/store"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8090"
	}
	s := store.New()
	s.Seed()
	api := httpapi.New(s)
	log.Printf("ضایعات‌یار backend listening on :%s", port)
	log.Fatal(http.ListenAndServe(":"+port, api.Routes()))
}
