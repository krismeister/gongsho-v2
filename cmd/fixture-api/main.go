// Command fixture-api is the Milestone A spike guest: a tiny mux with
// GET /health and POST /products (insert + read-back + log), using only
// the versioned SDK — no direct DB, no host imports outside the ABI.
package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"time"

	"github.com/krismeister/gongsho-v2/sdk/go/app"
	"github.com/krismeister/gongsho-v2/sdk/go/db"
	sdklog "github.com/krismeister/gongsho-v2/sdk/go/log"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		_ = app.JSON(w, 200, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /products", handleCreateProduct)
	if err := app.Run(mux); err != nil {
		os.Exit(1)
	}
}

func handleCreateProduct(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	var in struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil || in.Name == "" {
		app.Fail(w, 400, "INVALID_ARGUMENT", "name is required")
		return
	}
	res, err := db.Exec(ctx, "INSERT INTO products(name) VALUES (?)", in.Name)
	if err != nil {
		app.Fail(w, 500, "INTERNAL", "insert failed")
		return
	}
	var id int64
	if res.LastInsertID != nil {
		id = *res.LastInsertID
	}
	rows, err := db.Query(ctx, "SELECT id, name FROM products WHERE id = ?", id)
	if err != nil || len(rows.Values) != 1 {
		app.Fail(w, 500, "INTERNAL", "read-back failed")
		return
	}
	sdklog.Info(ctx, "product created", map[string]any{"id": id})
	_ = app.JSON(w, 201, map[string]any{"id": id, "name": in.Name})
}
