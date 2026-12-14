package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

func TestOAuthStateRoundTrip(t *testing.T) {
	state, err := newOAuthState()
	if err != nil {
		t.Fatal(err)
	}
	nonce := oauthStateNonce(state)
	if nonce == "" || strings.Contains(nonce, ".") {
		t.Fatalf("nonce %q must be the first dot-separated part", nonce)
	}
	// the provider echoes back only the nonce; the cookie carries the signature
	if got := validOAuthState(state); got != nonce {
		t.Fatalf("validated nonce %q does not match the sent state %q", got, nonce)
	}
}

func TestOAuthStateRejectsTampering(t *testing.T) {
	state, err := newOAuthState()
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(state, ".")
	// flip one hex digit of the nonce, keep the old signature
	nonce := []byte(parts[0])
	if nonce[0] == 'a' {
		nonce[0] = 'b'
	} else {
		nonce[0] = 'a'
	}
	tampered := string(nonce) + "." + parts[1] + "." + parts[2]
	if validOAuthState(tampered) != "" {
		t.Fatal("a tampered state must not validate")
	}
	if validOAuthState("garbage") != "" {
		t.Fatal("garbage must not validate")
	}
}

func TestOAuthStateRejectsExpired(t *testing.T) {
	payload := "nonce." + strconv.FormatInt(time.Now().Add(-time.Minute).Unix(), 10)
	expired := payload + "." + signOAuthState(payload)
	if validOAuthState(expired) != "" {
		t.Fatal("an expired state must not validate")
	}
}

func TestFetchOAuthUserReadsUserinfo(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "test-token", "token_type": "Bearer"})
		case "/userinfo":
			if r.Header.Get("Authorization") != "Bearer test-token" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"email": "user@example.com", "name": "Test User", "picture": "https://example.com/a.png"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	provider := oauthProvider{
		config: &oauth2.Config{
			ClientID:     "id",
			ClientSecret: "secret",
			RedirectURL:  server.URL + "/callback",
			Endpoint:     oauth2.Endpoint{AuthURL: server.URL + "/authorize", TokenURL: server.URL + "/token"},
		},
		userInfoURL: server.URL + "/userinfo",
	}

	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, oauthHTTPClient)
	user, err := fetchOAuthUser(ctx, provider, "test-code")
	if err != nil {
		t.Fatal(err)
	}
	if user.Email != "user@example.com" || user.Name != "Test User" || user.Picture != "https://example.com/a.png" {
		t.Fatalf("unexpected userinfo: %+v", user)
	}
}
