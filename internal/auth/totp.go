package auth

import (
	"context"
	"crypto/subtle"
	"time"

	"github.com/pquerna/otp/totp"

	"smail/internal/store"
)

type TOTPSetup struct {
	Secret     string `json:"secret"`
	OTPAuthURI string `json:"otpauthUri"`
}

func (s *Service) PrepareTOTP(ctx context.Context, sess Session) (TOTPSetup, error) {
	state, err := s.repo.AuthState(ctx)
	if err != nil {
		return TOTPSetup{}, err
	}
	if len(state.TOTP) != 0 {
		return TOTPSetup{}, store.ErrConflict
	}
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "SMail", AccountName: "admin", Period: totpPeriod})
	if err != nil {
		return TOTPSetup{}, err
	}
	state.PendingTOTP, err = s.cipher.Seal([]byte(key.Secret()), totpPurpose)
	if err != nil {
		return TOTPSetup{}, err
	}
	now := s.now().UTC()
	state.PendingOwner, state.PendingUntil = sess.record.TokenHash, now.Add(pendingLifetime)
	if err = s.repo.SaveAuth(ctx, state, sess.record, now, store.KeepSessions); err != nil {
		return TOTPSetup{}, err
	}
	return TOTPSetup{key.Secret(), key.URL()}, nil
}

func (s *Service) EnableTOTP(ctx context.Context, sess Session, code string) error {
	state, err := s.repo.AuthState(ctx)
	if err != nil {
		return err
	}
	now := s.now()
	if len(state.PendingTOTP) == 0 || state.PendingOwner != sess.record.TokenHash || !now.Before(state.PendingUntil) {
		return ErrTOTPCode
	}
	secret, err := s.cipher.Open(state.PendingTOTP, totpPurpose)
	if err != nil {
		return err
	}
	step, ok := matchStep(string(secret), code, now, -1)
	if !ok {
		return ErrTOTPCode
	}
	state.TOTP, state.LastTOTPStep = state.PendingTOTP, step
	clearPending(&state)
	return s.repo.SaveAuth(ctx, state, sess.record, now, store.KeepCurrentSession)
}

func (s *Service) DisableTOTP(ctx context.Context, sess Session, password string) error {
	state, err := s.repo.AuthState(ctx)
	if err != nil {
		return err
	}
	if err = s.checkPassword(state.PasswordHash, password); err != nil {
		return err
	}
	state.TOTP, state.LastTOTPStep = nil, -1
	clearPending(&state)
	return s.repo.SaveAuth(ctx, state, sess.record, s.now(), store.KeepCurrentSession)
}

func clearPending(state *store.AuthState) {
	state.PendingTOTP, state.PendingOwner, state.PendingUntil = nil, [32]byte{}, time.Time{}
}

func matchStep(secret, code string, now time.Time, last int64) (int64, bool) {
	if len(code) != 6 {
		return 0, false
	}
	current := now.Unix() / totpPeriod
	for _, offset := range [...]int64{0, -1, 1} {
		step := current + offset
		if step <= last || step < 0 {
			continue
		}
		expected, err := totp.GenerateCodeCustom(secret, time.Unix(step*totpPeriod, 0), totpOptions)
		if err == nil && subtle.ConstantTimeCompare([]byte(code), []byte(expected)) == 1 {
			return step, true
		}
	}
	return 0, false
}
