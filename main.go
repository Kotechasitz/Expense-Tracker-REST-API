package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	port := getenv("PORT", "8081")
	dbPath := getenv("DB_PATH", "expenses.db")

	db, err := openDB(dbPath)
	if err != nil {
		log.Fatalf("open database %q: %v", dbPath, err)
	}
	addr := ":" + port
	log.Printf("listening on %s (database: %s)", addr, dbPath)
	log.Fatal(http.ListenAndServe(addr, routes(db)))
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
