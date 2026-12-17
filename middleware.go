package main

import (
	"net/http"

	"github.com/JacopoMereu/bootdev-Chirpy/internal/auth"
	"github.com/google/uuid"
)

func (cfg *apiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg.fileserverHits.Add(1)
		next.ServeHTTP(w, r)
	})
}

type authedHandler func(
	w http.ResponseWriter,
	r *http.Request,
	userID uuid.UUID,
)

func (cfg *apiConfig) middlewareAuth(next authedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, err := auth.GetBearerToken(r.Header)
		if err != nil || token == "" {
			respondWithError(w, http.StatusUnauthorized,
				"Missing or invalid access token", nil)
			return
		}

		userID, err := auth.ValidateJWT(token, cfg.JWT_secret)
		if err != nil || userID == uuid.Nil {
			respondWithError(w, http.StatusUnauthorized,
				"Invalid access token", nil)
			return
		}

		next(w, r, userID)
	}
}
