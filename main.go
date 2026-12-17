package main

import _ "github.com/lib/pq"
import (
	"database/sql"
	"github.com/JacopoMereu/bootdev-Chirpy/internal/database"
	"github.com/joho/godotenv"
	"log"
	"net/http"
	"os"
	"sync/atomic"
)

type apiConfig struct {
	fileserverHits atomic.Int32
	dbQueries      *database.Queries
	JWT_secret     string
	Polka_key      string
}

func main() {
	const filepathRoot = "./static"
	const port = "8080"

	godotenv.Load()

	// DB
	dbURL := os.Getenv("DB_URL")
	log.Printf("Connecting to POSTGRESQL database...")
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	// JWT
	tokenSecret := os.Getenv("JWT_SECRET")
	if tokenSecret == "" {
		log.Fatal("JWT_SECRET is not set")
	}

	// Polka
	polkaKey := os.Getenv("POLKA_KEY")
	if polkaKey == "" {
		log.Fatal("POLKA_KEY is not set")
	}

	// Server state
	apiCfg := apiConfig{
		fileserverHits: atomic.Int32{},
		dbQueries:      database.New(db),
		JWT_secret:     tokenSecret,
		Polka_key:      polkaKey,
	}

	/* Router */
	mux := http.NewServeMux()
	mux.Handle("/app/", apiCfg.middlewareMetricsInc(http.StripPrefix("/app", http.FileServer(http.Dir(filepathRoot)))))
	// Public endpoints, no auth required
	mux.HandleFunc("GET /api/healthz", handlerReadiness)
	mux.HandleFunc("POST /api/users", apiCfg.handlerUsersCreate)
	mux.HandleFunc("POST /api/login", apiCfg.handlerLogin)
	mux.HandleFunc("GET /api/chirps", apiCfg.handlerChirpsRead)
	mux.HandleFunc("GET /api/chirps/{chirpID}", apiCfg.handlerChirpsReadByID)

	// Public endpoints, auth required
	mux.HandleFunc("PUT /api/users", apiCfg.middlewareAuth(apiCfg.handlerUsersUpdate))
	mux.HandleFunc("POST /api/chirps", apiCfg.middlewareAuth(apiCfg.handlerChirpsCreate))
	mux.HandleFunc("DELETE /api/chirps/{chirpID}", apiCfg.middlewareAuth(apiCfg.handlerChirpsDeleteByID))

	// Refresh-tokens endpoints
	mux.HandleFunc("POST /api/refresh", apiCfg.handlerRefresh)
	mux.HandleFunc("POST /api/revoke", apiCfg.handlerRevoke)

	// Protected endpoints, API Key required
	mux.HandleFunc("POST /api/polka/webhooks", apiCfg.handlerPolkaWebhook)

	// Admin endpoints, no auth required //TODO change this?
	mux.HandleFunc("GET /admin/metrics", apiCfg.handlerMetrics)
	mux.HandleFunc("POST /admin/reset", apiCfg.handlerReset)

	srv := &http.Server{
		Addr:    ":" + port,
		Handler: mux,
	}

	log.Printf("Serving files from %s on port: %s\n", filepathRoot, port)
	log.Fatal(srv.ListenAndServe())
}

func handlerReadiness(w http.ResponseWriter, r *http.Request) {
	respondWithPlainText(w, http.StatusOK, http.StatusText(http.StatusOK))
}
