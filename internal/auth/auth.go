package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// SessionTTL 是服务端 session 的有效期，与 cookie 最大存活期一致 (P1-后端5)。
const SessionTTL = 7 * 24 * time.Hour

type Auth struct {
	user string
	hash string
	mu   sync.Mutex
	// sess 存储 session token → 创建时间，ValidSession 检查时若超过 TTL 则删除并返回 false (P1-后端5)。
	sess map[string]time.Time
}

func New(user, passwordHash string) *Auth {
	return &Auth{user: user, hash: passwordHash, sess: map[string]time.Time{}}
}

func (a *Auth) Check(user, password string) bool {
	// 用户名用常量时间比较，避免时序攻击泄露有效用户名 (P2-9)。
	// subtle.ConstantTimeCompare 在内容不同时返回 0（长度不同也返回 0）。
	if subtle.ConstantTimeCompare([]byte(user), []byte(a.user)) != 1 {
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
	a.sess[tok] = time.Now()
	a.mu.Unlock()
	return tok
}

func (a *Auth) ValidSession(tok string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	createdAt, ok := a.sess[tok]
	if !ok {
		return false
	}
	// 超过 TTL 的 session 视为过期：删除并返回 false (P1-后端5)
	if time.Since(createdAt) > SessionTTL {
		delete(a.sess, tok)
		return false
	}
	return true
}

func (a *Auth) DropSession(tok string) {
	a.mu.Lock()
	delete(a.sess, tok)
	a.mu.Unlock()
}

// CleanupExpiredSessions 批量清理所有过期 session (P1-后端5)。
// 可由 main.go 启动定期 goroutine 调用，避免 sess map 无限增长。
func (a *Auth) CleanupExpiredSessions() {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for tok, createdAt := range a.sess {
		if now.Sub(createdAt) > SessionTTL {
			delete(a.sess, tok)
		}
	}
}
