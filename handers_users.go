package main

import (
	"github.com/google/uuid"
	"net/http"
	"encoding/json"
	"github.com/JacopoMereu/bootdev-Chirpy/internal/auth"
	"github.com/JacopoMereu/bootdev-Chirpy/internal/database"
	"database/sql"
)

func (cfg *apiConfig) handlerUsersCreate(w http.ResponseWriter, r *http.Request) {
	type ReqData struct {
		Email    string `json:"email"`
		Password string `json:"password"`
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

	respondWithJSON(w, http.StatusCreated, toUserResponse(userCreated_Sql))
}

func (cfg *apiConfig) handlerUsersUpdate(w http.ResponseWriter, r *http.Request, userID uuid.UUID) {
	type ReqData struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}

	// Read and parse request body
	var reqData ReqData
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&reqData); err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid request payload", err)
		return
	}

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

	respondWithJSON(w, http.StatusOK, toUserResponse(userCreated_Sql))

}
