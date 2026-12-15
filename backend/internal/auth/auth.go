// Package auth 提供内存会话管理(服务重启后需重新登录)。
package auth

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

type Session struct {
	UserID   int
	Username string
	Role     string
	Expires  time.Time
}

type Manager struct {
	mu       sync.Mutex
	sessions map[string]Session
	ttl      time.Duration
}

func NewManager(ttl time.Duration) *Manager {
	if ttl <= 0 {
		ttl = 12 * time.Hour
	}
	return &Manager{
		sessions: make(map[string]Session),
		ttl:      ttl,
	}
}

// Create 生成随机会话令牌。
func (m *Manager) Create(userID int, username, role string) (string, time.Time, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", time.Time{}, err
	}
	token := hex.EncodeToString(buf)
	expires := time.Now().Add(m.ttl)

	m.mu.Lock()
	defer m.mu.Unlock()
	m.purgeLocked()
	m.sessions[token] = Session{
		UserID:   userID,
		Username: username,
		Role:     role,
		Expires:  expires,
	}
	return token, expires, nil
}

func (m *Manager) Get(token string) (Session, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sess, ok := m.sessions[token]
	if !ok {
		return Session{}, false
	}
	if time.Now().After(sess.Expires) {
		delete(m.sessions, token)
		return Session{}, false
	}
	return sess, true
}

func (m *Manager) Delete(token string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, token)
}

func (m *Manager) purgeLocked() {
	now := time.Now()
	for token, sess := range m.sessions {
		if now.After(sess.Expires) {
			delete(m.sessions, token)
		}
	}
}
