package jwtutil

import (
	"testing"

	"github.com/golang-jwt/jwt/v5"
)

func TestGenerateTokenPairRefreshIDConsistency(t *testing.T) {
	t.Parallel()

	secret := testSecret
	sessionID := "test-session-id"

	_, refreshToken, _, _, refreshID, err := GenerateTokenPair(secret, sessionID, 15, 10080)
	if err != nil {
		t.Fatalf("GenerateTokenPair: %v", err)
	}

	if refreshID == "" {
		t.Fatal("returned refreshID is empty")
	}

	// The returned refreshID must match the jti embedded in the refresh token.
	parsed, _, err := new(jwt.Parser).ParseUnverified(refreshToken, jwt.MapClaims{})
	if err != nil {
		t.Fatalf("ParseUnverified: %v", err)
	}
	claims := parsed.Claims.(jwt.MapClaims)
	jti, _ := claims["jti"].(string)
	if jti == "" {
		t.Fatal("refresh token missing jti")
	}
	if jti != refreshID {
		t.Errorf("jti in token = %q, returned refreshID = %q (must match)", jti, refreshID)
	}
}

func TestGenerateTokenPairRefreshIDsAreUnique(t *testing.T) {
	t.Parallel()

	secret := testSecret
	sessionID := "test-session-id"

	_, _, _, _, id1, err := GenerateTokenPair(secret, sessionID, 15, 10080)
	if err != nil {
		t.Fatalf("first call: %v", err)
	}
	_, _, _, _, id2, err := GenerateTokenPair(secret, sessionID, 15, 10080)
	if err != nil {
		t.Fatalf("second call: %v", err)
	}

	if id1 == id2 {
		t.Errorf("two calls produced the same refreshID %q (must be unique)", id1)
	}
}
