package main

import (
	"net/http"
	"github.com/google/uuid"
	"time"
	"encoding/json"
	"github.com/JacopoMereu/bootdev-Chirpy/internal/auth"
	"github.com/JacopoMereu/bootdev-Chirpy/internal/database"
)

func (cfg *apiConfig) handlerLogin(w http.ResponseWriter, r *http.Request) {
	type ReqData struct {
		Email    string `json:"email"`
		Password string `json:"password"`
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
	token, err := auth.MakeJWT(userCreated_Sql.ID, cfg.JWT_secret, time.Hour)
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
	respondWithJSON(w, http.StatusOK, toLoginResponse(userCreated_Sql, token, refreshTokenString))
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

	w.WriteHeader(http.StatusNoContent)
}
