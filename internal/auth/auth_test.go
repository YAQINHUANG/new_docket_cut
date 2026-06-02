package auth

import (
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestCheckAndSession(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.DefaultCost)
	a := New("admin", string(hash))
	if !a.Check("admin", "secret") {
		t.Fatal("valid creds should pass")
	}
	if a.Check("admin", "wrong") {
		t.Fatal("wrong password should fail")
	}
	if a.Check("bob", "secret") {
		t.Fatal("wrong user should fail")
	}
	tok := a.NewSession()
	if tok == "" || !a.ValidSession(tok) {
		t.Fatal("session should be valid")
	}
	a.DropSession(tok)
	if a.ValidSession(tok) {
		t.Fatal("dropped session should be invalid")
	}
}
