// Package auth 实现单用户认证、会话与二步验证。
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"

	"path/filepath"
	"smail/internal/crypto"
	"smail/internal/localfile"
	"smail/internal/store"
)

var (
	ErrCredentials     = errors.New("用户名、密码或二步验证码错误")
	ErrCurrentPassword = errors.New("当前密码错误")
	ErrPassword        = errors.New("新密码至少 8 个字符，且不可超过 1024 字节")
	ErrSession         = errors.New("会话无效或已过期，请重新登录")
	ErrTOTPCode        = errors.New("验证码无效或待确认的密钥已过期")
	ErrBusy            = errors.New("认证请求繁忙，请稍后重试")
)

const (
	pendingLifetime = 10 * time.Minute
	totpPeriod      = 30
	totpPurpose     = "auth/totp"
)

var totpOptions = totp.ValidateOpts{Period: totpPeriod, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1}

type Repository interface {
	store.AuthRepository
	store.SessionRepository
}

type Service struct {
	repo        Repository
	cipher      *crypto.Cipher
	csrfKey     [32]byte
	ttl         time.Duration
	now         func() time.Time
	hashJobs    chan struct{}
	installPath string
}

func New(repo Repository, cipher *crypto.Cipher, key [32]byte, ttl time.Duration) *Service {
	s := &Service{repo: repo, cipher: cipher, ttl: ttl, now: time.Now, hashJobs: make(chan struct{}, 2)}
	h := hmac.New(sha256.New, key[:])
	h.Write([]byte("smail/auth/csrf-key/v1"))
	h.Sum(s.csrfKey[:0])
	return s
}

type Session struct {
	CSRFToken   string    `json:"csrfToken"`
	TOTPEnabled bool      `json:"totpEnabled"`
	ExpiresAt   time.Time `json:"expiresAt"`
	record      store.Session
}

func (s *Service) Initialized(ctx context.Context) (bool, error) {
	state, err := s.repo.AuthState(ctx)
	return state.Revision != 0, err
}

func (s *Service) Setup(ctx context.Context, installKey, username, password, email string) (Session, string, error) {
	initialized, err := s.Initialized(ctx)
	if err != nil {
		return Session{}, "", err
	}
	if initialized {
		return Session{}, "", store.ErrConflict
	}
	digest, err := s.repo.InstallHash(ctx)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return Session{}, "", err
	}
	supplied := InstallDigest(installKey)
	if subtle.ConstantTimeCompare(digest, supplied) != 1 {
		return Session{}, "", ErrInstall
	}
	username, email = strings.TrimSpace(username), strings.TrimSpace(email)
	if !userPattern.MatchString(username) || !ValidEmail(email) {
		return Session{}, "", ErrProfile
	}
	if !validNewPassword(password) {
		return Session{}, "", ErrPassword
	}
	hash, err := s.hash(password)
	if err != nil {
		return Session{}, "", err
	}
	sess, token, err := s.newSession(false)
	if err != nil {
		return Session{}, "", err
	}
	err = s.repo.Initialize(ctx, store.AuthState{Username: username, Email: email, PasswordHash: hash}, sess.record, supplied)
	if err == nil && s.installPath != "" {
		if os.Remove(s.installPath) == nil {
			_ = localfile.SyncDir(filepath.Dir(s.installPath))
		}
	}
	return sess, token, err
}

func (s *Service) Login(ctx context.Context, username, password, code string) (Session, string, error) {
	state, err := s.repo.AuthState(ctx)
	if err != nil {
		return Session{}, "", err
	}
	if state.Revision == 0 {
		return Session{}, "", ErrCredentials
	}
	if err = s.checkPassword(state.PasswordHash, password); err != nil {
		return Session{}, "", err
	}
	if !strings.EqualFold(state.Username, username) {
		return Session{}, "", ErrCredentials
	}
	var step *int64
	enabled := len(state.TOTP) != 0
	if enabled {
		secret, err := s.cipher.Open(state.TOTP, totpPurpose)
		if err != nil {
			return Session{}, "", err
		}
		matched, ok := matchStep(string(secret), code, s.now(), state.LastTOTPStep)
		if !ok {
			return Session{}, "", ErrCredentials
		}
		step = &matched
	}
	sess, token, err := s.newSession(enabled)
	if err != nil {
		return Session{}, "", err
	}
	if err = s.repo.CreateSession(ctx, sess.record, state.Revision, step); errors.Is(err, store.ErrConflict) {
		err = ErrCredentials
	}
	return sess, token, err
}

func (s *Service) Session(ctx context.Context, token string) (Session, error) {
	if len(token) != 43 {
		return Session{}, ErrSession
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(raw) != 32 {
		return Session{}, ErrSession
	}
	record, enabled, err := s.repo.Session(ctx, sha256.Sum256(raw), s.now())
	if errors.Is(err, store.ErrNotFound) {
		return Session{}, ErrSession
	}
	if err != nil {
		return Session{}, err
	}
	return s.sessionInfo(record, enabled), nil
}

func (s Session) CheckCSRF(token string) bool {
	return s.CSRFToken != "" && subtle.ConstantTimeCompare([]byte(s.CSRFToken), []byte(token)) == 1
}

func (s *Service) Logout(ctx context.Context, sess Session) error {
	return s.repo.DeleteSession(ctx, sess.record.TokenHash)
}

func (s *Service) ChangePassword(ctx context.Context, sess Session, oldPassword, newPassword string) error {
	if !validNewPassword(newPassword) {
		return ErrPassword
	}
	state, err := s.VerifyPassword(ctx, oldPassword)
	if err != nil {
		return err
	}
	state.PasswordHash, err = s.hash(newPassword)
	if err != nil {
		return err
	}
	clearPending(&state)
	return s.repo.SaveAuth(ctx, state, sess.record, s.now(), store.KeepCurrentSession)
}

func (s *Service) newSession(enabled bool) (Session, string, error) {
	var token [32]byte
	if _, err := rand.Read(token[:]); err != nil {
		return Session{}, "", err
	}
	now := s.now().UTC().Truncate(time.Microsecond)
	record := store.Session{TokenHash: sha256.Sum256(token[:]), CreatedAt: now, ExpiresAt: now.Add(s.ttl).Truncate(time.Microsecond)}
	return s.sessionInfo(record, enabled), base64.RawURLEncoding.EncodeToString(token[:]), nil
}

func (s *Service) sessionInfo(record store.Session, enabled bool) Session {
	mac := hmac.New(sha256.New, s.csrfKey[:])
	mac.Write(record.TokenHash[:])
	return Session{base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), enabled, record.ExpiresAt, record}
}

func (s *Service) hash(password string) (string, error) {
	select {
	case s.hashJobs <- struct{}{}:
		defer func() { <-s.hashJobs }()
		return hashPassword(password)
	default:
		return "", ErrBusy
	}
}

func (s *Service) checkPassword(encoded, password string) error {
	if len(password) > maxPassword {
		return ErrCredentials
	}
	select {
	case s.hashJobs <- struct{}{}:
		defer func() { <-s.hashJobs }()
	default:
		return ErrBusy
	}
	ok, err := verifyPassword(encoded, password)
	if err == nil && !ok {
		return ErrCredentials
	}
	return err
}
