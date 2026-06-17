package auth

import "testing"

func TestPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	ok, err := VerifyPassword("correct horse battery staple", hash)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected password to verify")
	}
	wrong, err := VerifyPassword("wrong", hash)
	if err != nil {
		t.Fatal(err)
	}
	if wrong {
		t.Fatal("expected wrong password to fail")
	}
}
