package auth

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Provider 认证后端接口。HRMS 当前只实现 local；LDAP 仅用于人员同步，不用于登录。
type Provider interface {
	Name() string
	Verify(username, password string) (bool, error)
	UserCount() int
}

// LocalProvider 基于配置中的账号哈希校验。
type LocalProvider struct {
	users     map[string]string
	dummyHash string
}

// NewLocalProvider 从账号列表创建本地认证后端。
func NewLocalProvider(users []struct{ Username, PasswordHash string }) (*LocalProvider, error) {
	m := make(map[string]string, len(users))
	for _, u := range users {
		name := strings.TrimSpace(u.Username)
		if name == "" || u.PasswordHash == "" {
			continue
		}
		m[name] = u.PasswordHash
	}
	dummy, err := HashPassword("hrms-dummy-password")
	if err != nil {
		return nil, err
	}
	return &LocalProvider{users: m, dummyHash: dummy}, nil
}

func (p *LocalProvider) Name() string { return "local" }

func (p *LocalProvider) UserCount() int { return len(p.users) }

// Verify 校验账号密码。用户不存在时也执行一次哈希运算，降低用户名枚举风险。
func (p *LocalProvider) Verify(username, password string) (bool, error) {
	hash, ok := p.users[username]
	if !ok {
		hash = p.dummyHash
	}
	valid := hash != "" && VerifyPassword(hash, password)
	return ok && valid, nil
}

const defaultSessionTTL = 12 * time.Hour

type session struct {
	username  string
	expiresAt time.Time
}

// Manager 管理会话，与认证后端解耦。
type Manager struct {
	mu       sync.Mutex
	provider Provider
	enabled  bool
	ttl      time.Duration
	sessions map[string]session
	now      func() time.Time
}

// NewManager 创建会话管理器。
func NewManager(provider Provider, enabled bool, ttlHours int) *Manager {
	ttl := time.Duration(ttlHours) * time.Hour
	if ttl <= 0 {
		ttl = defaultSessionTTL
	}
	return &Manager{
		provider: provider,
		enabled:  enabled,
		ttl:      ttl,
		sessions: make(map[string]session),
		now:      time.Now,
	}
}

func (m *Manager) Enabled() bool { return m != nil && m.enabled }
func (m *Manager) ProviderName() string {
	if m == nil || m.provider == nil {
		return "none"
	}
	return m.provider.Name()
}
func (m *Manager) UserCount() int {
	if m == nil || m.provider == nil {
		return 0
	}
	return m.provider.UserCount()
}

// Authenticate 委托 provider 校验账号密码。
func (m *Manager) Authenticate(username, password string) (bool, error) {
	if m == nil || m.provider == nil {
		return false, fmt.Errorf("未配置认证后端")
	}
	return m.provider.Verify(username, password)
}

// StartSession 创建会话令牌。
func (m *Manager) StartSession(username string) (string, time.Time, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", time.Time{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	expiresAt := m.now().Add(m.ttl)
	m.mu.Lock()
	m.cleanupLocked()
	m.sessions[token] = session{username: username, expiresAt: expiresAt}
	m.mu.Unlock()
	return token, expiresAt, nil
}

// Validate 校验令牌有效，返回用户名与过期时间。
func (m *Manager) Validate(token string) (string, time.Time, bool) {
	if m == nil || token == "" {
		return "", time.Time{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	current, ok := m.sessions[token]
	if !ok || !m.now().Before(current.expiresAt) {
		delete(m.sessions, token)
		return "", time.Time{}, false
	}
	return current.username, current.expiresAt, true
}

// Logout 注销令牌。
func (m *Manager) Logout(token string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	delete(m.sessions, token)
	m.mu.Unlock()
}

func (m *Manager) cleanupLocked() {
	now := m.now()
	for token, item := range m.sessions {
		if !now.Before(item.expiresAt) {
			delete(m.sessions, token)
		}
	}
}
