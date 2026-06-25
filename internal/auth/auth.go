package auth

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

type Auth struct {
	user string
	hash string
	mu   sync.Mutex
	sess map[string]struct{}
}

func New(user, passwordHash string) *Auth {
	return &Auth{user: user, hash: passwordHash, sess: map[string]struct{}{}}
}

func (a *Auth) Check(user, password string) bool {
	if user != a.user {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(a.hash), []byte(password)) == nil
}

func (a *Auth) NewSession() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		// rand.Read 失败极罕见（系统熵池枯竭）；失败时 panic，避免生成可预测的全零 token
		panic(fmt.Sprintf("auth: rand.Read failed: %v", err))
	}
	tok := hex.EncodeToString(b)
	a.mu.Lock()
	a.sess[tok] = struct{}{}
	a.mu.Unlock()
	return tok
}

func (a *Auth) ValidSession(tok string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, ok := a.sess[tok]
	return ok
}

func (a *Auth) DropSession(tok string) {
	a.mu.Lock()
	delete(a.sess, tok)
	a.mu.Unlock()
}
