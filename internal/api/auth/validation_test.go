package auth

import (
	"bizMate/internal/data/contracts"
	"bizMate/internal/data/dbx"
	"bizMate/internal/services/accounts"
	"errors"
	"strings"
	"testing"

	"github.com/go-playground/validator/v10"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

func TestIsUniqueViolation(t *testing.T) {
	if !dbx.IsUniqueViolation(&pgconn.PgError{Code: "23505"}) {
		t.Fatal("a Postgres unique violation (23505) must be detected")
	}
	if dbx.IsUniqueViolation(&pgconn.PgError{Code: "23503"}) {
		t.Fatal("a foreign key violation must not be treated as a duplicate email")
	}
	if dbx.IsUniqueViolation(errors.New("connection reset")) {
		t.Fatal("a non-Postgres error must not be treated as a duplicate email")
	}
}

func TestPasswordExceedsBcryptLimit(t *testing.T) {
	if _, err := bcrypt.GenerateFromPassword([]byte(strings.Repeat("a", 72)), bcrypt.MinCost); err != nil {
		t.Fatalf("bcrypt must accept 72 bytes: %v", err)
	}
	if _, err := bcrypt.GenerateFromPassword([]byte(strings.Repeat("a", 73)), bcrypt.MinCost); err == nil {
		t.Fatal("bcrypt must reject 73 bytes")
	}
	if accounts.ExceedsBcryptLimit(strings.Repeat("a", 72)) {
		t.Fatal("72 bytes must be accepted")
	}
	if !accounts.ExceedsBcryptLimit(strings.Repeat("a", 73)) {
		t.Fatal("73 bytes must be rejected")
	}
	// 40 two-byte characters pass the character cap but exceed bcrypt's byte cap.
	if !accounts.ExceedsBcryptLimit(strings.Repeat("é", 40)) {
		t.Fatal("a password over 72 bytes must be rejected even when under 72 characters")
	}
}

func TestRegisterPasswordValidationBounds(t *testing.T) {
	validate := validator.New()
	body := contracts.RegisterBodyReq{Name: "Bob", Email: "bob@example.com", Password: strings.Repeat("a", 72)}
	if err := validate.Struct(body); err != nil {
		t.Fatalf("72-character password must pass validation: %v", err)
	}

	body.Password = strings.Repeat("a", 73)
	if err := validate.Struct(body); err == nil {
		t.Fatal("73-character password must fail validation")
	}

	// The max tag counts characters, so the byte helper is what catches this.
	body.Password = strings.Repeat("é", 40)
	if err := validate.Struct(body); err != nil {
		t.Fatalf("40-character password must pass character validation: %v", err)
	}
	if !accounts.ExceedsBcryptLimit(body.Password) {
		t.Fatal("80-byte password must be rejected by the byte check")
	}
}
