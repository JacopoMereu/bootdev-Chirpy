package main

import (
	"net/http"
	"github.com/google/uuid"
	"encoding/json"
	"database/sql"
	"github.com/JacopoMereu/bootdev-Chirpy/internal/auth"
	"github.com/JacopoMereu/bootdev-Chirpy/internal/database"
)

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
		respondWithError(w, http.StatusBadRequest, "Invalid request payload ", err)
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
