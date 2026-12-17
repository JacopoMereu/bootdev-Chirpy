package main

import _ "github.com/lib/pq"
import (
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/JacopoMereu/bootdev-Chirpy/internal/auth"
	"github.com/JacopoMereu/bootdev-Chirpy/internal/database"
	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

func respondWithPlainText(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(code)
	w.Write([]byte(msg))
}

func respondWithJSON(w http.ResponseWriter, code int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	dat, err := json.Marshal(payload)
	if err != nil {
		log.Printf("Error marshalling JSON: %s", err)
		w.WriteHeader(500)
		return
	}
	w.WriteHeader(code)
	w.Write(dat)
}

func respondWithError(w http.ResponseWriter, code int, msg string, err error) {
	if err != nil {
		log.Println(err)
	}
	if code > 499 {
		log.Printf("Responding with 5XX error: %s", msg)
	}
	type errorResponse struct {
		Error string `json:"error"`
	}
	respondWithJSON(w, code, errorResponse{
		Error: msg,
	})
}

func validateChirp(body string) (string, error) {
	// Check max length
	const maxChirpLength = 140
	if len(body) > maxChirpLength {
		return "", fmt.Errorf("Chirp is too long")
	}

	badWords := map[string]struct{}{
		"kerfuffle": {},
		"sharbert":  {},
		"fornax":    {},
	}

	// Clean from bad words
	words := strings.Split(body, " ")
	for i, word := range words {
		loweredWord := strings.ToLower(word)
		if _, ok := badWords[loweredWord]; ok {
			words[i] = "****"
		}
	}
	cleaned := strings.Join(words, " ")

	return cleaned, nil
}

type apiConfig struct {
	fileserverHits atomic.Int32
	dbQueries      *database.Queries
	JWT_secret     string
	Polka_key      string
}

func main() {
	const filepathRoot = "."
	const port = "8080"

	godotenv.Load()

	// DB
	dbURL := os.Getenv("DB_URL")
	fmt.Printf("Connecting to database at: %s\n", dbURL)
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
	if os.Getenv("PLATFORM") != "dev" {
		http.Error(w, "Reset endpoint is only available in dev environment", http.StatusForbidden)
		return
	}
	cfg.fileserverHits.Store(0)
	// w.WriteHeader(http.StatusOK)
	// w.Write([]byte("Hits reset to 0"))
	cfg.dbQueries.DeleteAllUsers(r.Context())
	respondWithPlainText(w, http.StatusOK, "Hits reset to 0")

}

func (cfg *apiConfig) handlerChirpsCreate(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	type ReqData struct {
		Body string `json:"body"`
		// UserID uuid.UUID `json:"user_id"`
	}
	type OkResData struct {
		ID        uuid.UUID `json:"id"`
		CreatedAt time.Time `json:"created_at"`
		UpdatedAt time.Time `json:"updated_at"`
		Body      string    `json:"body"`
		UserID    uuid.UUID `json:"user_id"`
	}

	// Read the request body
	var reqData ReqData
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&reqData); err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid request payload", err)
		return
	}

	// // If auth: Validate JWT token
	// stringToken, err := auth.GetBearerToken(r.Header)
	// if err != nil || stringToken == "" {
	// 	respondWithError(w, http.StatusUnauthorized, "Missing or invalid JWT token", nil)
	// 	return
	// }
	// userIDFromToken, err := auth.ValidateJWT(stringToken, cfg.JWT_secret)
	// if err != nil {
	// 	respondWithError(w, http.StatusUnauthorized, "Invalid JWT token (error validating)", err)
	// 	return
	// }
	// if userIDFromToken == uuid.Nil {
	// 	respondWithError(w, http.StatusUnauthorized, "Invalid JWT token (invalid bearer token structure)", nil)
	// 	return
	// }

	// Evaluate and clean the chirp message
	validatedBody, err := validateChirp(reqData.Body)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}

	chirp, err := cfg.dbQueries.CreateChirp(r.Context(), database.CreateChirpParams{
		Body:   validatedBody,
		UserID: userID,
	})
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to create chirp", err)
		return
	}

	respondWithJSON(w, http.StatusCreated, OkResData{
		ID:        chirp.ID,
		CreatedAt: chirp.CreatedAt,
		UpdatedAt: chirp.UpdatedAt,
		Body:      chirp.Body,
		UserID:    chirp.UserID,
	})
}

func (cfg *apiConfig) handlerChirpsRead(w http.ResponseWriter, r *http.Request) {
	type ReqData struct {
		// Body string `json:"body"`
		// UserID uuid.UUID `json:"user_id"`
	}
	type OkResData struct {
		ID        uuid.UUID `json:"id"`
		CreatedAt time.Time `json:"created_at"`
		UpdatedAt time.Time `json:"updated_at"`
		Body      string    `json:"body"`
		UserID    uuid.UUID `json:"user_id"`
	}

	// If optional parameter author_id is provided, filter chirps by that user ID
	authorID := r.URL.Query().Get("author_id")
	var chirps []database.Chirp
	if err := error(nil); authorID != "" {
		// Validate the author ID
		if _, err = uuid.Parse(authorID); err != nil {
			respondWithError(w, http.StatusBadRequest, "Invalid author ID", nil)
			return
		}
		chirps, err = cfg.dbQueries.GetChirpsByUserID(r.Context(), uuid.MustParse(authorID))
		if err != nil {
			respondWithError(w, http.StatusNotFound, "Failed to get chirps by author ID", err)
			return
		}
	} else {
		chirps, err = cfg.dbQueries.GetChirps(r.Context()) //database.Chirp, error
		if err != nil {
			respondWithError(w, http.StatusNotFound, "Failed to get (all) chirps", err)
			return
		}
	}

	response := make([]OkResData, 0, len(chirps))

	for _, chirp := range chirps {
		response = append(response, OkResData(chirp))
	}

	if r.URL.Query().Get("sort") == "desc" { // chirps are already sorted ASC
		slices.Reverse(response)
	}
	respondWithJSON(w, http.StatusOK, response)

}

func (cfg *apiConfig) handlerChirpsReadByID(w http.ResponseWriter, r *http.Request) {
	type ReqData struct {
		// Body string `json:"body"`
		// UserID uuid.UUID `json:"user_id"`
	}
	type OkResData struct {
		ID        uuid.UUID `json:"id"`
		CreatedAt time.Time `json:"created_at"`
		UpdatedAt time.Time `json:"updated_at"`
		Body      string    `json:"body"`
		UserID    uuid.UUID `json:"user_id"`
	}

	// var reqData ReqData
	// decoder := json.NewDecoder(r.Body)
	// if err := decoder.Decode(&reqData); err != nil {
	// 	respondWithError(w, http.StatusBadRequest, "Invalid request payload", err)
	// 	return
	// }

	// validatedBody, err := validateChirp(reqData.Body)
	// if err != nil {
	// 	respondWithError(w, http.StatusBadRequest, err.Error(), nil)
	// 	return
	// }

	id := r.PathValue("chirpID")

	chirp, err := cfg.dbQueries.GetChirpsByID(r.Context(), uuid.MustParse(id)) //database.Chirp, error
	if err != nil {
		respondWithError(w, http.StatusNotFound, "Failed to read chirp (single)", err)
		return
	}
	// response := make([]OkResData, 0, len(chirps))

	// for _, chirp := range chirps {
	// response = append(response, OkResData(chirp))
	// }

	respondWithJSON(w, http.StatusOK, OkResData(chirp))

}

func (cfg *apiConfig) handlerChirpsDeleteByID(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	// // Check if Access (JWS) Token, else error
	// stringToken, err := auth.GetBearerToken(r.Header)
	// if err != nil || stringToken == "" {
	// 	respondWithError(w, http.StatusUnauthorized, "Missing or invalid JWT token", nil)
	// 	return
	// }
	// userIDFromToken, err := auth.ValidateJWT(stringToken, cfg.JWT_secret)
	// if err != nil {
	// 	respondWithError(w, http.StatusUnauthorized, "Invalid JWT token (error validating)", err)
	// 	return
	// }
	// if userIDFromToken == uuid.Nil {
	// 	respondWithError(w, http.StatusUnauthorized, "Invalid JWT token (invalid bearer token structure)", nil)
	// 	return
	// }

	chirpID := r.PathValue("chirpID")
	if chirpID == "" {
		respondWithError(w, http.StatusBadRequest, "Missing chirp ID in request path", nil)
		return
	}

	chirpToDeleteFromDB, err := cfg.dbQueries.GetChirpsByID(r.Context(), uuid.MustParse(chirpID))
	if err != nil {
		respondWithError(w, http.StatusNotFound, "Chirp not found", err)
		return
	}
	if chirpToDeleteFromDB.UserID != userID {
		respondWithError(w, http.StatusForbidden, "You do not have permission to delete this chirp", nil)
		return
	}

	_, err = cfg.dbQueries.DeleteChirpByIDAndUserID(r.Context(), database.DeleteChirpByIDAndUserIDParams{
		ID:     uuid.MustParse(chirpID),
		UserID: userID,
	})
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to delete chirp", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (cfg *apiConfig) handlerLogin(w http.ResponseWriter, r *http.Request) {
	type ReqData struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		// ExpiresInSeconds *int `json:"expires_in_seconds"`
	}
	type OkResData struct {
		ID           uuid.UUID `json:"id"`
		CreatedAt    time.Time `json:"created_at"`
		UpdatedAt    time.Time `json:"updated_at"`
		Email        string    `json:"email"`
		IsChirpyRed  bool      `json:"is_chirpy_red"`
		Token        string    `json:"token"`
		RefreshToken string    `json:"refresh_token"`
	}

	// Read the request body
	var reqData ReqData
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&reqData); err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid request payload", err)
		return
	}

	// Check mandatory fields
	if reqData.Email == "" || reqData.Password == "" {
		respondWithError(w, http.StatusBadRequest, "Email and password are required", nil)
		return
	}

	// Optional fields
	timeDuration := time.Hour // default to 1 hour
	// if reqData.ExpiresInSeconds != nil && *reqData.ExpiresInSeconds > 60*60 {
	// 	timeDuration = time.Duration(*reqData.ExpiresInSeconds) * time.Second
	// }

	// Check if the user exists in db. Return the result
	userCreated_Sql, err := cfg.dbQueries.GetUsersByEmail(r.Context(), reqData.Email)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Failed to create user", err)
		return
	}
	if match, err := auth.CheckPasswordHash(reqData.Password, userCreated_Sql.PasswordHash); !match || err != nil {
		respondWithError(w, http.StatusUnauthorized, "Incorrect email or password", nil)
		return
	}

	// Generate JWT token (access token) for the user
	token, err := auth.MakeJWT(userCreated_Sql.ID, cfg.JWT_secret, timeDuration)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to generate JWT token", err)
		return
	}

	// Generate refresh token for the user
	refreshTokenString := auth.MakeRefreshToken()
	refreshTokenExpiresAt := time.Now().Add(60 * 24 * time.Hour) // 60 days
	_, err = cfg.dbQueries.CreateRefreshToken(r.Context(), database.CreateRefreshTokenParams{
		Token:     refreshTokenString,
		UserID:    userCreated_Sql.ID,
		ExpiresAt: refreshTokenExpiresAt,
	})
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to create refresh token", err)
		return
	}

	// Return the user data and token in the response
	respondWithJSON(w, http.StatusOK, OkResData{ID: userCreated_Sql.ID, CreatedAt: userCreated_Sql.CreatedAt, UpdatedAt: userCreated_Sql.UpdatedAt, Email: userCreated_Sql.Email, IsChirpyRed: userCreated_Sql.IsChirpyRed.Bool, Token: token, RefreshToken: refreshTokenString})
}

func (cfg *apiConfig) handlerRefresh(w http.ResponseWriter, r *http.Request) {
	// Return the new JWT token in the response
	type OkResData struct {
		Token string `json:"token"`
	}

	refreshTokenString, err := auth.GetBearerToken(r.Header)
	if err != nil || refreshTokenString == "" {
		respondWithError(w, http.StatusUnauthorized, "Missing refresh token", nil)
		return
	}

	refreshTokenFromDB, err := cfg.dbQueries.GetRefreshTokenByToken(r.Context(), refreshTokenString)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Invalid refresh token", err)
		return
	}

	// Check if the refresh token has been revoked
	if refreshTokenFromDB.RevokedAt.Valid {
		respondWithError(w, http.StatusUnauthorized, "Refresh token has been revoked", nil)
		return
	}

	// Check if the refresh token has expired
	if time.Now().After(refreshTokenFromDB.ExpiresAt) {
		respondWithError(w, http.StatusUnauthorized, "Refresh token has expired", nil)
		return
	}

	// Generate a new JWT token (access token) for the user
	newToken, err := auth.MakeJWT(refreshTokenFromDB.UserID, cfg.JWT_secret, time.Hour)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to generate new JWT token", err)
		return
	}

	respondWithJSON(w, http.StatusOK, OkResData{Token: newToken})
}

func (cfg *apiConfig) handlerRevoke(w http.ResponseWriter, r *http.Request) {
	refreshTokenString, err := auth.GetBearerToken(r.Header)
	if err != nil || refreshTokenString == "" {
		respondWithError(w, http.StatusUnauthorized, "Missing refresh token", nil)
		return
	}

	_, err = cfg.dbQueries.RevokeRefreshToken(r.Context(), refreshTokenString)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Invalid refresh token", err)
		return
	}

	// // Check if the refresh token has been revoked
	// if refreshTokenFromDB.RevokedAt.Valid {
	// 	respondWithError(w, http.StatusUnauthorized, "Refresh token has been revoked", nil)
	// 	return
	// }

	// // Check if the refresh token has expired
	// if time.Now().After(refreshTokenFromDB.ExpiresAt) {
	// 	respondWithError(w, http.StatusUnauthorized, "Refresh token has expired", nil)
	// 	return
	// }

	// // Generate a new JWT token (access token) for the user
	// newToken, err := auth.MakeJWT(refreshTokenFromDB.UserID, cfg.JWT_secret, time.Hour)
	// if err != nil {
	// 	respondWithError(w, http.StatusInternalServerError, "Failed to generate new JWT token", err)
	// 	return
	// }
	w.WriteHeader(http.StatusNoContent)
}

func (cfg *apiConfig) handlerUsersCreate(w http.ResponseWriter, r *http.Request) {
	type ReqData struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	type OkResData struct {
		ID          uuid.UUID `json:"id"`
		CreatedAt   time.Time `json:"created_at"`
		UpdatedAt   time.Time `json:"updated_at"`
		Email       string    `json:"email"`
		IsChirpyRed bool      `json:"is_chirpy_red"`
	}

	var reqData ReqData
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&reqData); err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid request payload", err)
		return
	}

	hashed_password, err := auth.HashPassword(reqData.Password)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to hash password", err)
		return
	}
	userCreated_Sql, err := cfg.dbQueries.CreateUser(r.Context(), database.CreateUserParams{
		Email:        reqData.Email,
		PasswordHash: hashed_password,
		IsChirpyRed:  sql.NullBool{Valid: true, Bool: false},
	})
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to create user", err)
		return
	}

	respondWithJSON(w, http.StatusCreated, OkResData{ID: userCreated_Sql.ID, CreatedAt: userCreated_Sql.CreatedAt, UpdatedAt: userCreated_Sql.UpdatedAt, Email: userCreated_Sql.Email, IsChirpyRed: userCreated_Sql.IsChirpyRed.Bool})
}

func (cfg *apiConfig) handlerUsersUpdate(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	type ReqData struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	type OkResData struct {
		ID          uuid.UUID `json:"id"`
		CreatedAt   time.Time `json:"created_at"`
		UpdatedAt   time.Time `json:"updated_at"`
		Email       string    `json:"email"`
		IsChirpyRed bool      `json:"is_chirpy_red"`
	}

	// Read and parse request body
	var reqData ReqData
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&reqData); err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid request payload", err)
		return
	}

	// // Check if Access (JWS) Token, else error
	// stringToken, err := auth.GetBearerToken(r.Header)
	// if err != nil || stringToken == "" {
	// 	respondWithError(w, http.StatusUnauthorized, "Missing or invalid JWT token", nil)
	// 	return
	// }
	// userIDFromToken, err := auth.ValidateJWT(stringToken, cfg.JWT_secret)
	// if err != nil {
	// 	respondWithError(w, http.StatusUnauthorized, "Invalid JWT token (error validating)", err)
	// 	return
	// }
	// if userIDFromToken == uuid.Nil {
	// 	respondWithError(w, http.StatusUnauthorized, "Invalid JWT token (invalid bearer token structure)", nil)
	// 	return
	// }

	// Update the user in the database
	new_email := reqData.Email
	new_hashed_password, err := auth.HashPassword(reqData.Password)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to hash password", err)
		return
	}
	userCreated_Sql, err := cfg.dbQueries.UpdateUser(r.Context(), database.UpdateUserParams{
		ID:           userID,
		Email:        new_email,
		PasswordHash: new_hashed_password,
	})
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to create user", err)
		return
	}

	respondWithJSON(w, http.StatusOK, OkResData{ID: userCreated_Sql.ID, CreatedAt: userCreated_Sql.CreatedAt, UpdatedAt: userCreated_Sql.UpdatedAt, Email: userCreated_Sql.Email, IsChirpyRed: userCreated_Sql.IsChirpyRed.Bool})

}

func (cfg *apiConfig) handlerPolkaWebhook(w http.ResponseWriter, r *http.Request) {
	type ReqData struct {
		Event string `json:"event"`
		Data  struct {
			UserID uuid.UUID `json:"user_id"`
		} `json:"data"`
	}
	ONLY_EVENT_WE_CARE := "user.upgraded"

	var reqData ReqData
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&reqData); err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid request payload", err)
		return
	}

	if reqData.Event != ONLY_EVENT_WE_CARE {
		respondWithError(w, http.StatusNoContent, "Event not supported; ignored", nil)
		return
	}

	if key, err := auth.GetAPIKey(r.Header); err != nil || key != cfg.Polka_key {
		respondWithError(w, http.StatusUnauthorized, "Invalid Polka API key", err)
		return
	}

	// Update the user's red_chirpy status in the database
	_, err := cfg.dbQueries.UpdateRedChirpyOfUserID(r.Context(), database.UpdateRedChirpyOfUserIDParams{
		ID:          reqData.Data.UserID,
		IsChirpyRed: sql.NullBool{Valid: true, Bool: true},
	})
	if err != nil {
		if err == sql.ErrNoRows {
			respondWithError(w, http.StatusNotFound, "User not found", err)
			return
		}
		respondWithError(w, http.StatusInternalServerError, "Failed to update user's red_chirpy status", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
