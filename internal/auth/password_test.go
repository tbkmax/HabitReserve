package auth

import "testing"

func TestHashAndCheckPassword(t *testing.T) {
	hash, err := HashPassword("a-secure-password")
	if err != nil {
		t.Fatal(err)
	}
	if hash == "a-secure-password" {
		t.Fatal("password was stored as plain text")
	}
	if !CheckPassword(hash, "a-secure-password") {
		t.Fatal("correct password was rejected")
	}
	if CheckPassword(hash, "wrong-password") {
		t.Fatal("wrong password was accepted")
	}
}
