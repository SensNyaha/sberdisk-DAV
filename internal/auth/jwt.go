package auth

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

type TokenTimes struct {
	CreatedAt time.Time
	ExpiresAt time.Time
}

// Times extracts *unverified* JWT claims for scheduling only. Never use this
// to prove identity; only the SberDisk server can validate its JWT signature.
func Times(token string) (TokenTimes, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return TokenTimes{}, errors.New("JWT must have three segments")
	}
	b, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return TokenTimes{}, fmt.Errorf("decode JWT payload: %w", err)
	}
	var values struct {
		CreatedAt float64 `json:"createdAt"`
		ExpiredAt float64 `json:"expiredAt"`
		Exp       float64 `json:"exp"`
	}
	if err := json.Unmarshal(b, &values); err != nil {
		return TokenTimes{}, errors.New("invalid JWT payload")
	}
	expiry := values.ExpiredAt
	if expiry == 0 {
		expiry = values.Exp
	}
	if expiry <= 0 {
		return TokenTimes{}, errors.New("JWT does not include expiration")
	}
	result := TokenTimes{ExpiresAt: time.UnixMilli(int64(expiry * 1000)).UTC()}
	if values.CreatedAt > 0 {
		result.CreatedAt = time.UnixMilli(int64(values.CreatedAt * 1000)).UTC()
	}
	return result, nil
}
