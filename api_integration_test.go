package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestChirpyAPI exercises a running Chirpy server through HTTP only.
// WARNING: It resets the database. Use a disposable development database.
// Set CHIRPY_TEST_URL explicitly to enable the test.
func TestChirpyAPI(t *testing.T) {
	baseURL := strings.TrimRight(os.Getenv("CHIRPY_TEST_URL"), "/")
	if baseURL == "" {
		t.Skip("set CHIRPY_TEST_URL to enable the destructive integration test")
	}
	parsedURL, err := url.Parse(baseURL)
	if err != nil || parsedURL == nil || parsedURL.Scheme != "http" ||
		(parsedURL.Hostname() != "localhost" && parsedURL.Hostname() != "127.0.0.1" && parsedURL.Hostname() != "::1") {
		t.Fatal("CHIRPY_TEST_URL must be a local HTTP server; use a disposable database")
	}
	polkaKey := os.Getenv("CHIRPY_TEST_POLKA_KEY")
	if polkaKey == "" {
		t.Fatal("set CHIRPY_TEST_POLKA_KEY to the running server's POLKA_KEY")
	}

	client := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	request := func(method, path, authorization string, payload any, wantStatus int) []byte {
		t.Helper()
		var body io.Reader
		if payload != nil {
			data, err := json.Marshal(payload)
			if err != nil {
				t.Fatal(err)
			}
			body = bytes.NewReader(data)
		}
		req, err := http.NewRequest(method, baseURL+path, body)
		if err != nil {
			t.Fatal(err)
		}
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if authorization != "" {
			req.Header.Set("Authorization", authorization)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != wantStatus {
			t.Fatalf("%s %s: got HTTP %d, want %d; response: %s", method, path, res.StatusCode, wantStatus, data)
		}
		if wantStatus == http.StatusNoContent && len(data) != 0 {
			t.Fatalf("%s %s: expected an empty response", method, path)
		}
		return data
	}

	decode := func(data []byte, target any) {
		t.Helper()
		if err := json.Unmarshal(data, target); err != nil {
			t.Fatalf("invalid JSON response: %v", err)
		}
	}

	check := func(ok bool, message string) {
		t.Helper()
		if !ok {
			t.Fatal(message)
		}
	}

	type credentials struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	type userResponse struct {
		ID           string    `json:"id"`
		CreatedAt    time.Time `json:"created_at"`
		UpdatedAt    time.Time `json:"updated_at"`
		Email        string    `json:"email"`
		IsChirpyRed  bool      `json:"is_chirpy_red"`
		Token        string    `json:"token"`
		RefreshToken string    `json:"refresh_token"`
	}
	type chirpResponse struct {
		ID        string    `json:"id"`
		CreatedAt time.Time `json:"created_at"`
		UpdatedAt time.Time `json:"updated_at"`
		Body      string    `json:"body"`
		UserID    string    `json:"user_id"`
	}
	bearer := func(token string) string { return "Bearer " + token }

	readUser := func(data []byte, email string) userResponse {
		t.Helper()
		var user userResponse
		decode(data, &user)
		check(user.ID != "" && user.ID != "00000000-0000-0000-0000-000000000000", "missing user ID")
		check(user.Email == email, "incorrect user email")
		check(!user.CreatedAt.IsZero() && !user.UpdatedAt.IsZero(), "missing user timestamps")
		var fields map[string]json.RawMessage
		decode(data, &fields)
		for _, key := range []string{"id", "email", "created_at", "updated_at", "is_chirpy_red"} {
			_, exists := fields[key]
			check(exists, "missing JSON field: "+key)
		}
		for key := range fields {
			check(!strings.Contains(strings.ToLower(key), "password"), "password field exposed in user response")
		}
		return user
	}

	register := func(creds credentials) userResponse {
		t.Helper()
		user := readUser(request("POST", "/api/users", "", creds, 201), creds.Email)
		check(!user.IsChirpyRed, "new user should not be Chirpy Red")
		return user
	}
	login := func(creds credentials) userResponse {
		t.Helper()
		user := readUser(request("POST", "/api/login", "", creds, 200), creds.Email)
		check(user.Token != "" && user.RefreshToken != "", "login did not return both tokens")
		return user
	}
	readChirp := func(data []byte) chirpResponse {
		t.Helper()
		var chirp chirpResponse
		decode(data, &chirp)
		var fields map[string]json.RawMessage
		decode(data, &fields)
		for _, key := range []string{"id", "body", "user_id", "created_at", "updated_at"} {
			_, exists := fields[key]
			check(exists, "missing JSON field: "+key)
		}
		return chirp
	}
	createChirp := func(user userResponse, body, expectedBody string) chirpResponse {
		t.Helper()
		chirp := readChirp(request("POST", "/api/chirps", bearer(user.Token), map[string]string{"body": body}, 201))
		check(chirp.ID != "" && chirp.ID != "00000000-0000-0000-0000-000000000000", "missing chirp ID")
		check(chirp.Body == expectedBody, "incorrect chirp body")
		check(chirp.UserID == user.ID, "incorrect chirp owner")
		check(!chirp.CreatedAt.IsZero() && !chirp.UpdatedAt.IsZero(), "missing chirp timestamps")
		return chirp
	}
	list := func(query string) []chirpResponse {
		t.Helper()
		var raw []json.RawMessage
		decode(request("GET", "/api/chirps"+query, "", nil, 200), &raw)
		check(raw != nil, "expected a JSON array, not null")
		chirps := make([]chirpResponse, 0, len(raw))
		for _, item := range raw {
			chirps = append(chirps, readChirp(item))
		}
		return chirps
	}
	assertChirps := func(got []chirpResponse, want ...chirpResponse) {
		t.Helper()
		// check(len(got) == len(want), "unexpected number of chirps")
		if len(got) != len(want) {
			t.Fatalf(
				"Unexpected number of chirps: expected %d, got %d\n"+
					"Expected: %+v\n"+
					"Received: %+v",
				len(want), len(got), want, got,
			)
		}
		for i, chirp := range got {
			check(chirp.ID == want[i].ID && chirp.Body == want[i].Body && chirp.UserID == want[i].UserID &&
				chirp.CreatedAt.Equal(want[i].CreatedAt) && chirp.UpdatedAt.Equal(want[i].UpdatedAt), "incorrect chirp or chirp order")
		}
	}

	t.Log("Health, reset and metrics")
	check(string(request("GET", "/api/healthz", "", nil, 200)) == "OK", "unexpected health response")
	request("POST", "/admin/reset", "", nil, 200)
	check(strings.Contains(string(request("GET", "/admin/metrics", "", nil, 200)), "visited 0 times"), "metrics were not reset")
	request("GET", "/app/", "", nil, 200)
	check(strings.Contains(string(request("GET", "/admin/metrics", "", nil, 200)), "visited 1 times"), "file server counter did not increment")
	assertChirps(list(""))

	t.Log("Walt and Skyler: registration, login and chirp creation")
	waltCreds := credentials{Email: "walt@breakingbad.com", Password: "123456"}
	skylerCreds := credentials{Email: "skyler@breakingbad.com", Password: "000111"}
	waltAccount := register(waltCreds)
	walt := login(waltCreds)
	check(walt.ID == waltAccount.ID, "Walt's login returned a different user ID")
	walt1 := createChirp(walt, "I'm the one who knocks!", "I'm the one who knocks!")
	walt2 := createChirp(walt, "Gale!", "Gale!")
	skylerAccount := register(skylerCreds)
	skyler := login(skylerCreds)
	check(skyler.ID == skylerAccount.ID && skyler.ID != walt.ID, "incorrect Skyler user ID")
	skyler1 := createChirp(skyler, "Mr President....", "Mr President....")

	t.Log("Chirp filtering, sorting and lookup")
	assertChirps(list("?author_id="+walt.ID), walt1, walt2)
	assertChirps(list("?author_id="+skyler.ID), skyler1)
	assertChirps(list("?author_id="+walt.ID+"&sort=desc"), walt2, walt1)
	all := list("")
	assertChirps(all, walt1, walt2, skyler1)
	slices.Reverse(all)
	assertChirps(list("?sort=desc"), all...)
	single := readChirp(request("GET", "/api/chirps/"+walt1.ID, "", nil, 200))
	assertChirps([]chirpResponse{single}, walt1)
	request("GET", "/api/chirps?author_id=invalid", "", nil, 400)

	t.Log("Authentication and chirp validation")
	request("POST", "/api/login", "", credentials{Email: walt.Email, Password: "wrong"}, 401)
	request("POST", "/api/chirps", "", map[string]string{"body": "No token"}, 401)
	request("POST", "/api/chirps", bearer("invalid"), map[string]string{"body": "Bad token"}, 401)
	request("POST", "/api/chirps", bearer(walt.Token), map[string]string{"body": strings.Repeat("a", 141)}, 400)
	cleaned := createChirp(walt, "Kerfuffle sharbert FORNAX", "**** **** ****")
	assertChirps(list("?author_id="+walt.ID), walt1, walt2, cleaned)

	t.Log("Chirp deletion and ownership")
	request("DELETE", "/api/chirps/"+walt1.ID, "", nil, 401)
	request("DELETE", "/api/chirps/"+walt1.ID, bearer(skyler.Token), nil, 403)
	request("DELETE", "/api/chirps/"+walt1.ID, bearer(walt.Token), nil, 204)
	request("GET", "/api/chirps/"+walt1.ID, "", nil, 404)
	request("DELETE", "/api/chirps/"+walt1.ID, bearer(walt.Token), nil, 404)
	assertChirps(list("?author_id="+walt.ID), walt2, cleaned)

	t.Log("Refresh and revoke tokens")
	request("POST", "/api/refresh", "", nil, 401)
	request("POST", "/api/refresh", bearer(walt.Token), nil, 401)
	var refreshed struct {
		Token string `json:"token"`
	}
	decode(request("POST", "/api/refresh", bearer(walt.RefreshToken), nil, 200), &refreshed)
	check(refreshed.Token != "", "refresh did not return an access token")
	walt.Token = refreshed.Token
	createChirp(walt, "Refreshed access token", "Refreshed access token")
	request("POST", "/api/revoke", "", nil, 401)
	request("POST", "/api/revoke", bearer(walt.RefreshToken), nil, 204)
	request("POST", "/api/refresh", bearer(walt.RefreshToken), nil, 401)

	t.Log("Update user credentials")
	newCreds := credentials{Email: "heisenberg@breakingbad.com", Password: "new-password"}
	request("PUT", "/api/users", "", newCreds, 401)
	updated := readUser(request("PUT", "/api/users", bearer(walt.Token), newCreds, 200), newCreds.Email)
	check(updated.ID == walt.ID, "user update changed the user ID")
	request("POST", "/api/login", "", waltCreds, 401)
	request("POST", "/api/login", "", credentials{Email: newCreds.Email, Password: waltCreds.Password}, 401)
	walt = login(newCreds)
	check(walt.ID == updated.ID, "updated credentials returned a different user")

	t.Log("Polka webhook")
	upgrade := map[string]any{"event": "user.upgraded", "data": map[string]string{"user_id": skyler.ID}}
	request("POST", "/api/polka/webhooks", "", upgrade, 401)
	request("POST", "/api/polka/webhooks", "ApiKey "+polkaKey+"-wrong", upgrade, 401)
	check(!login(skylerCreds).IsChirpyRed, "unauthorized webhook upgraded the user")
	ignored := map[string]any{"event": "user.ignored", "data": map[string]string{"user_id": skyler.ID}}
	request("POST", "/api/polka/webhooks", "ApiKey "+polkaKey, ignored, 204)
	check(!login(skylerCreds).IsChirpyRed, "ignored webhook upgraded the user")
	request("POST", "/api/polka/webhooks", "ApiKey "+polkaKey, upgrade, 204)
	check(login(skylerCreds).IsChirpyRed, "webhook did not upgrade Skyler")
	check(!login(newCreds).IsChirpyRed, "webhook upgraded the wrong user")
}
