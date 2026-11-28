package auth

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"errors"
	"fmt"
	"math/big"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"smail/internal/localfile"
	"smail/internal/store"
)

var ErrProfile = errors.New("用户名、邮箱或系统通知账户无效")
var ErrInstall = errors.New("安装 Key 无效，无法初始化")
var ErrReset = errors.New("重置验证码无效或已过期")
var userPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{3,32}$`)
var codePattern = regexp.MustCompile(`^[0-9]{6}$`)

const InstallFile = "install-key.txt"

func InstallDigest(value string) []byte {
	key := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(value), "-", ""))
	h := sha256.Sum256([]byte(key))
	return h[:]
}
func (s *Service) PrepareInstall(ctx context.Context, dir string) (string, error) {
	s.installPath = filepath.Join(dir, InstallFile)
	initialized, err := s.Initialized(ctx)
	if err != nil {
		return "", err
	}
	if initialized {
		if err = os.Remove(s.installPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", errors.New("无法删除过期安装 Key 文件")
		}
		return "", nil
	}
	for range 2 {
		raw, err := localfile.Read(s.installPath, 80)
		if err == nil {
			value := strings.TrimSpace(string(raw))
			if len(value) != 29 {
				return "", errors.New("安装 Key 文件格式无效")
			}
			if err = s.repo.SaveInstallHash(ctx, InstallDigest(value)); err != nil {
				return "", err
			}
			return value, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", errors.New("无法读取安装 Key 文件，请检查权限（0600）")
		}
		var entropy [15]byte
		if _, err = rand.Read(entropy[:]); err != nil {
			return "", err
		}
		rawKey := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(entropy[:])
		var parts []string
		for i := 0; i < len(rawKey); i += 4 {
			parts = append(parts, rawKey[i:i+4])
		}
		value := strings.Join(parts, "-")
		err = localfile.Publish(s.installPath, bytes.NewBufferString(value+"\n"), true)
		if err != nil && !errors.Is(err, os.ErrExist) {
			return "", errors.New("无法保存安装 Key 文件")
		}
	}
	return "", errors.New("无法加载安装 Key")
}
func ValidEmail(email string) bool {
	if len(email) > 254 || !strings.Contains(email, "@") {
		return false
	}
	a, err := mail.ParseAddress(email)
	return err == nil && a.Name == "" && a.Address == email && !strings.ContainsAny(email, "\r\n")
}
func (s *Service) State(ctx context.Context) (store.AuthState, error) { return s.repo.AuthState(ctx) }
func (s *Service) VerifyPassword(ctx context.Context, password string) (store.AuthState, error) {
	st, err := s.repo.AuthState(ctx)
	if err != nil {
		return st, err
	}
	if st.Revision == 0 {
		return st, ErrSession
	}
	err = s.checkPassword(st.PasswordHash, password)
	if errors.Is(err, ErrCredentials) {
		err = ErrCurrentPassword
	}
	return st, err
}
func (s *Service) Profile(ctx context.Context, sess Session, password, username, email, notify string) (store.AuthState, error) {
	username = strings.TrimSpace(username)
	email = strings.TrimSpace(email)
	if !userPattern.MatchString(username) || email != "" && !ValidEmail(email) {
		return store.AuthState{}, ErrProfile
	}
	state, err := s.VerifyPassword(ctx, password)
	if err != nil {
		return state, err
	}
	state.Username, state.Email, state.NotifyAccountID = username, email, notify
	return state, s.repo.SaveAuth(ctx, state, sess.record, s.now(), store.KeepSessions)
}

func Matches(state store.AuthState, identity string) bool {
	id := strings.TrimSpace(identity)
	return state.Revision != 0 && (strings.EqualFold(state.Username, id) || state.Email != "" && strings.EqualFold(state.Email, id))
}
func (s *Service) resetDigest(code string) []byte {
	h := hmac.New(sha256.New, s.csrfKey[:])
	h.Write([]byte("smail/password-reset/v1:" + code))
	return h.Sum(nil)
}
func (s *Service) NewReset(ctx context.Context, state store.AuthState) (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	digest := s.resetDigest(code)
	// 避免随机碰撞使最近一个已送达的验证码继续有效。
	last, err := s.repo.PasswordReset(ctx)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return "", err
	}
	if subtle.ConstantTimeCompare(last.Digest, digest) == 1 {
		code = fmt.Sprintf("%06d", (n.Int64()+1)%1_000_000)
		digest = s.resetDigest(code)
	}
	return code, s.repo.CreatePasswordReset(ctx, state.Revision, digest, s.now().Add(10*time.Minute))
}
func (s *Service) ResetCurrent(ctx context.Context, state store.AuthState, code string) bool {
	r, err := s.repo.PasswordReset(ctx)
	return err == nil && r.Revision == state.Revision && r.ExpiresAt.After(s.now()) && subtle.ConstantTimeCompare(r.Digest, s.resetDigest(code)) == 1
}
func (s *Service) ConfirmReset(ctx context.Context, id, code, password string) error {
	if !validNewPassword(password) {
		return ErrPassword
	}
	st, err := s.repo.AuthState(ctx)
	if err != nil {
		return err
	}
	r, err := s.repo.PasswordReset(ctx)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	if !Matches(st, id) || r.Revision != st.Revision || !r.ExpiresAt.After(s.now()) || r.Attempts >= 5 {
		return ErrReset
	}
	if !codePattern.MatchString(code) || subtle.ConstantTimeCompare(r.Digest, s.resetDigest(code)) != 1 {
		if err = s.repo.FailPasswordReset(ctx, r.Digest); err != nil {
			return err
		}
		return ErrReset
	}
	hash, err := s.hash(password)
	if err != nil {
		return err
	}
	err = s.repo.ResetPassword(ctx, st.Revision, hash, r.Digest, s.now())
	if errors.Is(err, store.ErrConflict) {
		return ErrReset
	}
	return err
}
func (s *Service) ResetLocal(ctx context.Context, username, password string) error {
	if !validNewPassword(password) {
		return ErrPassword
	}
	st, err := s.repo.AuthState(ctx)
	if err != nil {
		return err
	}
	if st.Revision == 0 || !strings.EqualFold(st.Username, username) {
		return ErrCredentials
	}
	hash, err := s.hash(password)
	if err != nil {
		return err
	}
	return s.repo.ResetPassword(ctx, st.Revision, hash, nil, s.now())
}
