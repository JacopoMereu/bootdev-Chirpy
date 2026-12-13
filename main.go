package main

import (
	"fmt"
	"log"
	"net/http"
	"sync/atomic"
	"encoding/json"
	"strings"
)

type apiConfig struct {
	fileserverHits atomic.Int32
}

func main() {
	const filepathRoot = "."
	const port = "8080"

	apiCfg := apiConfig{
		fileserverHits: atomic.Int32{},
	}

	mux := http.NewServeMux()
	mux.Handle("/app/", apiCfg.middlewareMetricsInc(http.StripPrefix("/app", http.FileServer(http.Dir(filepathRoot)))))
	mux.HandleFunc("GET /api/healthz", handlerReadiness)
	mux.HandleFunc("GET /admin/metrics", apiCfg.handlerMetrics)
	mux.HandleFunc("POST /admin/reset", apiCfg.handlerReset)
	mux.HandleFunc("POST /api/validate_chirp", apiCfg.handlerValidateChirp)

	srv := &http.Server{
		Addr:    ":" + port,
		Handler: mux,
	}

	log.Printf("Serving files from %s on port: %s\n", filepathRoot, port)
	log.Fatal(srv.ListenAndServe())
}


func handlerReadiness(w http.ResponseWriter, r *http.Request) {
	w.Header().Add("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(http.StatusText(http.StatusOK)))
}

func (cfg *apiConfig) handlerMetrics(w http.ResponseWriter, r *http.Request) {
	w.Header().Add("Content-Type", "text/html")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(fmt.Sprintf("<html><body><h1>Welcome, Chirpy Admin</h1><p>Chirpy has been visited %d times!</p></body></html>", cfg.fileserverHits.Load())))
}

func (cfg *apiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg.fileserverHits.Add(1)
		next.ServeHTTP(w, r)
	})
}

func (cfg *apiConfig) handlerReset(w http.ResponseWriter, r *http.Request) {
	cfg.fileserverHits.Store(0)
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("Hits reset to 0"))
}


func (cfg *apiConfig) handlerValidateChirp(w http.ResponseWriter, r *http.Request) {
	fmt.Println("Received request to validate chirp")
	decoder := json.NewDecoder(r.Body)
	var reqData struct {
		Body string `json:"body"`
	}
	fmt.Println("Received request to validate chirp")
	if err := decoder.Decode(&reqData); err != nil {
		http.Error(w, "Invalid request payload", http.StatusBadRequest)
		return
	}

	fmt.Printf("Received chirp: %s\n", reqData.Body)
	var okResData struct {
		CleanedBody string `json:"cleaned_body"`
	}
	var errResData struct {
		Error string `json:"error"`
	}

	w.Header().Set("Content-Type", "application/json")
	if len(reqData.Body) > 140 {
		fmt.Printf("Chirp exceeds 140 characters: %d\n", len(reqData.Body))
		errResData.Error = "Chirp exceeds 140 characters"
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(errResData)
		return
	}

	swearWords := []string{"kerfuffle", "sharbert", "fornax"}
	newBody := make([]string, 0, len(strings.Split(reqData.Body, " "))) 
	// replace swear words with asterisks, no errors
	for _, word := range strings.Split(reqData.Body, " ") {
		for _, swear := range swearWords {
			if strings.ToLower(word) == swear {
				word = strings.Repeat("*", 4)
				break
			}
		}
		newBody = append(newBody, word)
	}
	okResData.CleanedBody =  strings.Join(newBody, " ")
	fmt.Printf("Chirp is valid: %s\n", okResData.CleanedBody)
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(okResData)
}