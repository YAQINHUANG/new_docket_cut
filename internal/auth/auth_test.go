package auth

import (
	"testing"
	"time"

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

// TestSessionTTL 验证超过 TTL 的 session 自动失效 (P1-后端5)。
// cookie 有效期 7 天，服务端 session 也应在 7 天后过期，避免无限期留存。
func TestSessionTTL(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.DefaultCost)
	a := New("admin", string(hash))
	tok := a.NewSession()
	if !a.ValidSession(tok) {
		t.Fatal("fresh session should be valid")
	}

	// 手动将 session 创建时间回拨到 8 天前（超过 7 天 TTL）
	a.mu.Lock()
	a.sess[tok] = time.Now().Add(-8 * 24 * time.Hour)
	a.mu.Unlock()

	if a.ValidSession(tok) {
		t.Fatal("session older than 7 days should be invalid")
	}
	// 验证过期 session 已被清理
	a.mu.Lock()
	_, exists := a.sess[tok]
	a.mu.Unlock()
	if exists {
		t.Fatal("expired session should be removed from map")
	}
}

// TestSessionWithinTTL 验证未过期的 session 仍然有效 (P1-后端5)。
func TestSessionWithinTTL(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.DefaultCost)
	a := New("admin", string(hash))
	tok := a.NewSession()

	// 回拨到 6 天前（仍在 7 天 TTL 内）
	a.mu.Lock()
	a.sess[tok] = time.Now().Add(-6 * 24 * time.Hour)
	a.mu.Unlock()

	if !a.ValidSession(tok) {
		t.Fatal("session within 7 days should still be valid")
	}
}

// TestCleanupExpiredSessions 验证批量清理过期 session (P1-后端5)。
func TestCleanupExpiredSessions(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.DefaultCost)
	a := New("admin", string(hash))

	// 创建 3 个 session：1 个过期、2 个有效
	expired := a.NewSession()
	valid1 := a.NewSession()
	valid2 := a.NewSession()

	a.mu.Lock()
	a.sess[expired] = time.Now().Add(-8 * 24 * time.Hour)
	a.mu.Unlock()

	a.CleanupExpiredSessions()

	if a.ValidSession(expired) {
		t.Fatal("expired session should be cleaned up")
	}
	if !a.ValidSession(valid1) || !a.ValidSession(valid2) {
		t.Fatal("valid sessions should not be cleaned up")
	}
}

// TestAuthCheckConstantTime 验证用户名比较使用常量时间 (P2-9)。
// 修复前：user != a.user 使用非常量时间比较，存在时序攻击风险。
// 修复后：使用 subtle.ConstantTimeCompare。
// 本测试验证功能正确性（不泄露有效用户名），时序特性由 subtle 包保证。
func TestAuthCheckConstantTime(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.DefaultCost)
	a := New("admin", string(hash))

	// 正确用户名 + 正确密码 → 通过
	if !a.Check("admin", "secret") {
		t.Fatal("valid creds should pass")
	}

	// 正确用户名 + 错误密码 → 失败
	if a.Check("admin", "wrong") {
		t.Fatal("wrong password should fail")
	}

	// 错误用户名（长度不同）+ 任意密码 → 失败
	if a.Check("bob", "secret") {
		t.Fatal("wrong user (shorter) should fail")
	}

	// 错误用户名（长度相同，前缀匹配）+ 任意密码 → 失败
	if a.Check("admir", "secret") {
		t.Fatal("wrong user (same length, prefix match) should fail")
	}

	// 错误用户名（长度相同，完全不同）+ 任意密码 → 失败
	if a.Check("xxxxx", "secret") {
		t.Fatal("wrong user (same length, different) should fail")
	}

	// 空用户名 → 失败
	if a.Check("", "secret") {
		t.Fatal("empty user should fail")
	}
}
