package auth

import (
	"testing"
	"time"
)

func TestHashAndCheckPassword(t *testing.T) {
	hash, err := HashPassword("MatKhauManh#2026")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !CheckPassword(hash, "MatKhauManh#2026") {
		t.Fatal("expected CheckPassword to succeed for matching password")
	}
	if CheckPassword(hash, "SaiMatKhau") {
		t.Fatal("expected CheckPassword to fail for non-matching password")
	}
}

func TestSignAndParseToken(t *testing.T) {
	secret := "test-secret-with-enough-entropy-32-chars"
	token, err := SignToken(secret, "user-uuid-123", "buyer@example.com", "customer", time.Hour)
	if err != nil {
		t.Fatalf("SignToken failed: %v", err)
	}
	claims, err := ParseToken(secret, token)
	if err != nil {
		t.Fatalf("ParseToken failed: %v", err)
	}
	if claims.UserID != "user-uuid-123" || claims.Email != "buyer@example.com" || claims.Role != "customer" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
	if _, err := ParseToken("wrong-secret-key", token); err == nil {
		t.Fatal("expected ParseToken to reject token signed with different secret")
	}
}
