package main

import (
	"net/http"
	"github.com/google/uuid"
	"fmt"
	"strings"
	"encoding/json"
	"github.com/JacopoMereu/bootdev-Chirpy/internal/database"
	"slices"
)

func validateChirpMessage(body string) (string, error) {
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

func (cfg *apiConfig) handlerChirpsCreate(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	type ReqData struct {
		Body string `json:"body"`
		// UserID uuid.UUID `json:"user_id"`
	}

	// Read the request body
	var reqData ReqData
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&reqData); err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid request payload", err)
		return
	}

	// Evaluate and clean the chirp message
	validatedBody, err := validateChirpMessage(reqData.Body)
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

	respondWithJSON(w, http.StatusCreated, toChirpResponse(chirp))
}

func (cfg *apiConfig) handlerChirpsRead(w http.ResponseWriter, r *http.Request) {
	var chirps []database.Chirp
	var err error

	authorID := r.URL.Query().Get("author_id")

	// If optional parameter author_id is provided, filter chirps by that user ID
	if authorID != "" {
		// Validate the author ID
		userUUID, parseErr := uuid.Parse(authorID)
		if parseErr != nil {
			respondWithError(w, http.StatusBadRequest, "Invalid author ID", parseErr)
			return
		}
		chirps, err = cfg.dbQueries.GetChirpsByUserID(r.Context(), userUUID)
	} else {
		chirps, err = cfg.dbQueries.GetChirps(r.Context())
	}

	if err != nil {
		respondWithError(w, http.StatusNotFound, "Failed to get chirps", err)
		return
	}

	response := make([]ChirpResponse, 0, len(chirps))

	for _, chirp := range chirps {
		response = append(response, toChirpResponse(chirp))
	}

	if r.URL.Query().Get("sort") == "desc" { // chirps are already sorted ASC
		slices.Reverse(response)
	}
	respondWithJSON(w, http.StatusOK, response)

}

func (cfg *apiConfig) handlerChirpsReadByID(w http.ResponseWriter, r *http.Request) {
	// type ReqData struct {} // No request body expected for this endpoint

	chirpUUID, err := uuid.Parse(r.PathValue("chirpID"))
	if err != nil {
		respondWithError(w, http.StatusBadRequest,
			"Invalid chirp ID", nil)
		return
	}

	chirpFromDB, err := cfg.dbQueries.GetChirpsByID(r.Context(), chirpUUID) //database.Chirp, error
	if err != nil {
		respondWithError(w, http.StatusNotFound, "Failed to read chirp (single)", err)
		return
	}

	respondWithJSON(w, http.StatusOK, toChirpResponse(chirpFromDB))

}

func (cfg *apiConfig) handlerChirpsDeleteByID(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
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
