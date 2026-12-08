package auth

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/SensNyaha/sberdisk-DAV/pkg/sberdisk"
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
	gate           chan struct{} // Serializes credential IO and renewal.
	Store          FileSource
	Source         Renewer
	Threshold      time.Duration
	RetryInterval  time.Duration
	lastFailure    time.Time
	lastFailureFor [sha256.Size]byte // Credential generation only, never raw JWT or logs.
	lastError      error
	now            func() time.Time
}

func NewManager(file string, source Renewer) *Manager {
	return &Manager{gate: make(chan struct{}, 1), Store: FileSource{Path: file}, Source: source,
		Threshold: 5 * 24 * time.Hour, RetryInterval: 5 * time.Minute, now: time.Now}
}

func (m *Manager) lock(ctx context.Context) error {
	select {
	case m.gate <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		m.unlock()
		return err
	}
	return nil
}

func (m *Manager) unlock() { <-m.gate }

func (m *Manager) Credentials(ctx context.Context) (sberdisk.Credentials, error) {
	if err := m.lock(ctx); err != nil {
		return sberdisk.Credentials{}, err
	}
	defer m.unlock()
	snapshot, err := m.Store.snapshot()
	if err != nil {
		return sberdisk.Credentials{}, fmt.Errorf("%w: %v", ErrActionRequired, err)
	}
	current := snapshot.credentials
	if snapshot.err != nil {
		if m.Source == nil {
			return current, fmt.Errorf("%w: %v", ErrActionRequired, snapshot.err)
		}
		if m.coolingDown("") {
			return sberdisk.Credentials{}, ErrActionRequired
		}
		return m.renewLocked(ctx, snapshot)
	}
	m.discardOldFailure(current.Authorization)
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
	if m.coolingDown(current.Authorization) {
		if now.Before(tt.ExpiresAt) {
			return current, nil
		}
		return current, ErrActionRequired
	}
	next, e := m.renewLocked(ctx, snapshot)
	if e == nil || errors.Is(e, errTokenChanged) || ctx.Err() != nil {
		return next, e
	}
	if now.Before(tt.ExpiresAt) {
		return current, nil
	} // use still-valid credentials
	return current, e
}

// Called only with the gate held. Failure throttling is shared by preemptive renewal,
// missing-store recovery and automatic 401 refresh. External credential
// replacement gets its own generation; no bearer token is retained here.
func (m *Manager) coolingDown(jwt string) bool {
	return !m.lastFailure.IsZero() && sha256.Sum256([]byte(jwt)) == m.lastFailureFor &&
		m.now().Sub(m.lastFailure) < m.RetryInterval
}

func (m *Manager) discardOldFailure(jwt string) {
	if !m.lastFailure.IsZero() && sha256.Sum256([]byte(jwt)) != m.lastFailureFor {
		// Status describes this credential generation's renewal state;
		// it is never proof that the remote API accepts a JWT.
		m.lastFailure = time.Time{}
		m.lastFailureFor = [sha256.Size]byte{}
		m.lastError = nil
	}
}

func (m *Manager) renewLocked(ctx context.Context, snapshot tokenSnapshot) (sberdisk.Credentials, error) {
	current := snapshot.credentials
	if snapshot.err != nil {
		// A partially decoded JSON object is not usable credentials.
		// Use the same missing-store generation as Credentials/401 paths.
		current = sberdisk.Credentials{}
	}
	failure := func(err error) {
		m.lastFailure = m.now()
		m.lastFailureFor = sha256.Sum256([]byte(current.Authorization))
		m.lastError = err
	}
	if m.Source == nil {
		failure(ErrActionRequired)
		return sberdisk.Credentials{}, ErrActionRequired
	}
	newCreds, err := m.Source.Renew(ctx)
	if ctx.Err() != nil {
		return sberdisk.Credentials{}, ctx.Err()
	}
	if err != nil {
		failure(ErrActionRequired)
		return sberdisk.Credentials{}, ErrActionRequired
	}
	newCreds.Authorization = strings.TrimSpace(newCreds.Authorization)
	if newCreds.Authorization == "" || newCreds.Authorization == current.Authorization {
		// Returning the rejected/near-expiry JWT is not a successful
		// renewal. Preserve the file and throttle this failure as well.
		failure(ErrActionRequired)
		return sberdisk.Credentials{}, ErrActionRequired
	}
	stored, _, err := m.Store.saveIfCurrent(ctx, snapshot.revision, newCreds)
	if err != nil {
		if ctx.Err() != nil {
			return sberdisk.Credentials{}, ctx.Err()
		}
		failure(err)
		return sberdisk.Credentials{}, fmt.Errorf("persist renewed token: %w", err)
	}
	m.lastFailure = time.Time{}
	m.lastFailureFor = [sha256.Size]byte{}
	m.lastError = nil
	return stored, nil
}

// ForceRefresh is explicitly invoked after HTTP 401 or by an operator.
// Do not retry the original HTTP request more than once.
func (m *Manager) ForceRefresh(ctx context.Context) (sberdisk.Credentials, error) {
	if err := m.lock(ctx); err != nil {
		return sberdisk.Credentials{}, err
	}
	defer m.unlock()
	snapshot, err := m.Store.snapshot()
	if err != nil {
		return sberdisk.Credentials{}, fmt.Errorf("%w: %v", ErrActionRequired, err)
	}
	return m.renewLocked(ctx, snapshot)
}

// RefreshIfUnchanged avoids a thundering herd of refreshes after concurrent 401s.
func (m *Manager) RefreshIfUnchanged(ctx context.Context, failedJWT string) error {
	if err := m.lock(ctx); err != nil {
		return err
	}
	defer m.unlock()
	snapshot, err := m.Store.snapshot()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrActionRequired, err)
	}
	if snapshot.err == nil && snapshot.credentials.Authorization != failedJWT {
		m.discardOldFailure(snapshot.credentials.Authorization)
		return nil
	}
	failedGeneration := snapshot.credentials.Authorization
	if snapshot.err != nil {
		failedGeneration = ""
	}
	if m.coolingDown(failedGeneration) {
		return ErrActionRequired
	}
	_, err = m.renewLocked(ctx, snapshot)
	return err
}
func (m *Manager) Status() (string, error) {
	return m.StatusContext(context.Background())
}

// StatusContext respects the same cancellation boundary as credential renewal.
func (m *Manager) StatusContext(ctx context.Context) (string, error) {
	if err := m.lock(ctx); err != nil {
		return "", err
	}
	defer m.unlock()
	if m.lastError != nil {
		return "action_required", m.lastError
	}
	return "ready", nil
}
