package auth

import (
	"testing"

	"bizMate/internal/data/repository"
)

func TestCanRecoverAccountRequiresAVerifiedCredentialsAccount(t *testing.T) {
	cases := []struct {
		name string
		user repository.User
		want bool
	}{
		{"verified credentials", repository.User{Provider: repository.PROVIDER_CREDENTIALS, EmailVerified: true}, true},
		{"unverified credentials", repository.User{Provider: repository.PROVIDER_CREDENTIALS, EmailVerified: false}, false},
		{"oauth is recovered by the provider", repository.User{Provider: "google", EmailVerified: true}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := canRecoverAccount(tc.user); got != tc.want {
				t.Fatalf("canRecoverAccount() = %v, want %v", got, tc.want)
			}
		})
	}
}
