package main

import (
    "time"

    "github.com/google/uuid"
    "github.com/JacopoMereu/bootdev-Chirpy/internal/database"
)

type ChirpResponse struct {
    ID        uuid.UUID `json:"id"`
    CreatedAt time.Time `json:"created_at"`
    UpdatedAt time.Time `json:"updated_at"`
    Body      string    `json:"body"`
    UserID    uuid.UUID `json:"user_id"`
}

type UserResponse struct {
    ID          uuid.UUID `json:"id"`
    CreatedAt   time.Time `json:"created_at"`
    UpdatedAt   time.Time `json:"updated_at"`
    Email       string    `json:"email"`
    IsChirpyRed bool      `json:"is_chirpy_red"`
}

type LoginResponse struct {
    UserResponse
    Token        string `json:"token"`
    RefreshToken string `json:"refresh_token"`
}

func toChirpResponse(chirp database.Chirp) ChirpResponse {
    return ChirpResponse{
        ID:        chirp.ID,
        CreatedAt: chirp.CreatedAt,
        UpdatedAt: chirp.UpdatedAt,
        Body:      chirp.Body,
        UserID:    chirp.UserID,
    }
}

func toUserResponse(user database.User) UserResponse {
    return UserResponse{
        ID:          user.ID,
        CreatedAt:   user.CreatedAt,
        UpdatedAt:   user.UpdatedAt,
        Email:       user.Email,
        IsChirpyRed: user.IsChirpyRed.Bool,
    }
}

func toLoginResponse(user database.User, token string, refreshToken string) LoginResponse {
	return LoginResponse{
		UserResponse: toUserResponse(user),
		Token:        token,
		RefreshToken: refreshToken,
	}
}