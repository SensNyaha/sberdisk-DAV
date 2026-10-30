package auth

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"example.com/go-sberdisk/pkg/sberdisk"
)

// ErrActionRequired indicates SSO/MFA/phone/CAPTCHA or missing credentials need a human.
// Callers must not attempt to bypass this state.
var ErrActionRequired = errors.New("action_required: interactive sign-in or credential renewal needed")

// Renewer only returns a new SberDisk JWT, not browser cookies or Sber ID SSO state.
type Renewer interface {
	Renew(context.Context) (sberdisk.Credentials, error)
}
type RenewFunc func(context.Context) (sberdisk.Credentials, error)

func (f RenewFunc) Renew(ctx context.Context) (sberdisk.Credentials, error) { return f(ctx) }

// Manager serializes refresh and atomically writes credentials; mounted rclone can
// request credentials on every operation without restarting or remounting.
// JWT payload expiration is UNVERIFIED and used only as a refresh hint.
type Manager struct {
	mu            sync.Mutex
	Store         FileSource
	Source        Renewer
	Threshold     time.Duration
	RetryInterval time.Duration
	lastFailure   time.Time
	lastError     error
	now           func() time.Time
}

func NewManager(file string, source Renewer) *Manager {
	return &Manager{Store: FileSource{Path: file}, Source: source,
		Threshold: 5 * 24 * time.Hour, RetryInterval: 5 * time.Minute, now: time.Now}
}
func (m *Manager) Credentials(ctx context.Context) (sberdisk.Credentials, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	current, err := m.Store.Credentials(ctx)
	if err != nil {
		if m.Source == nil {
			return current, fmt.Errorf("%w: %v", ErrActionRequired, err)
		}
		return m.renewLocked(ctx)
	}
	tt, err := Times(current.Authorization)
	if err != nil {
		return current, nil
	} // server is the only authority
	now := m.now()
	if now.Add(m.Threshold).Before(tt.ExpiresAt) {
		return current, nil
	}
	if m.Source == nil {
		if now.Before(tt.ExpiresAt) {
			return current, nil
		}
		return current, ErrActionRequired
	}
	if !m.lastFailure.IsZero() && now.Sub(m.lastFailure) < m.RetryInterval {
		if now.Before(tt.ExpiresAt) {
			return current, nil
		}
		return current, ErrActionRequired
	}
	next, e := m.renewLocked(ctx)
	if e == nil {
		return next, nil
	}
	if now.Before(tt.ExpiresAt) {
		return current, nil
	} // use still-valid credentials
	return current, e
}
func (m *Manager) renewLocked(ctx context.Context) (sberdisk.Credentials, error) {
	if m.Source == nil {
		return sberdisk.Credentials{}, ErrActionRequired
	}
	newCreds, err := m.Source.Renew(ctx)
	if err != nil {
		m.lastFailure = m.now()
		m.lastError = ErrActionRequired
		return sberdisk.Credentials{}, ErrActionRequired
	}
	if newCreds.Authorization == "" {
		m.lastFailure = m.now()
		m.lastError = ErrActionRequired
		return sberdisk.Credentials{}, ErrActionRequired
	}
	if err := Save(m.Store.Path, newCreds); err != nil {
		m.lastFailure = m.now()
		m.lastError = err
		return sberdisk.Credentials{}, fmt.Errorf("persist renewed token: %w", err)
	}
	m.lastFailure = time.Time{}
	m.lastError = nil
	return newCreds, nil
}

// ForceRefresh is explicitly invoked after HTTP 401 or by an operator.
// Do not retry the original HTTP request more than once.
func (m *Manager) ForceRefresh(ctx context.Context) (sberdisk.Credentials, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.renewLocked(ctx)
}

// RefreshIfUnchanged avoids a thundering herd of refreshes after concurrent 401s.
func (m *Manager) RefreshIfUnchanged(ctx context.Context, failedJWT string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	current, err := m.Store.Credentials(ctx)
	if err == nil && current.Authorization != failedJWT {
		return nil
	}
	_, err = m.renewLocked(ctx)
	return err
}
func (m *Manager) Status() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.lastError != nil {
		return "action_required", m.lastError
	}
	return "ready", nil
}
