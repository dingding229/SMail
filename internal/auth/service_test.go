package auth

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"smail/internal/crypto"
	"smail/internal/store"
	"smail/internal/store/sqlite"
)

const testPassword = "test-password-1"

func testService(t *testing.T) (*Service, *sqlite.DB) {
	t.Helper()
	db, err := sqlite.New(context.Background(), filepath.Join(t.TempDir(), "auth.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	key := [32]byte{1, 2}
	cipher, err := crypto.New(key)
	if err != nil {
		t.Fatal(err)
	}
	return New(db, cipher, key, time.Hour), db
}

func TestSessionPasswordAndExpiry(t *testing.T) {
	s, db := testService(t)
	ctx := context.Background()
	now := time.Date(2026, 1, 2, 3, 4, 5, 123456789, time.UTC)
	s.now = func() time.Time { return now }
	if ok, err := s.Initialized(ctx); ok || err != nil {
		t.Fatalf("初始状态错误：%v / %v", ok, err)
	}
	if _, _, err := s.Setup(ctx, "short"); !errors.Is(err, ErrPassword) {
		t.Fatalf("短密码未被拒绝：%v", err)
	}
	sess, token, err := s.Setup(ctx, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	state, err := db.AuthState(ctx)
	if err != nil || !strings.HasPrefix(state.PasswordHash, "$argon2id$") || strings.Contains(state.PasswordHash, testPassword) {
		t.Fatalf("散列持久化不正确：%v", err)
	}
	if !sess.CheckCSRF(sess.CSRFToken) || sess.CheckCSRF(token) || sess.CheckCSRF("") {
		t.Fatal("CSRF 验证不正确")
	}
	if _, _, err := s.Setup(ctx, testPassword); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("重复初始化未被拒绝：%v", err)
	}
	if _, _, err := s.Login(ctx, "wrong-password", ""); !errors.Is(err, ErrCredentials) {
		t.Fatalf("错误密码未被拒绝：%v", err)
	}
	other, otherToken, err := s.Login(ctx, testPassword, "")
	if err != nil || sess.CheckCSRF(other.CSRFToken) {
		t.Fatalf("会话令牌未隔离：%v", err)
	}
	if got, err := s.Session(ctx, token); err != nil || got != sess {
		t.Fatalf("无法找回原有会话：%v", err)
	}
	if err := s.ChangePassword(ctx, sess, testPassword, "test-password-2"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Session(ctx, otherToken); !errors.Is(err, ErrSession) {
		t.Fatalf("旧会话未撤销：%v", err)
	}
	if _, err := s.Session(ctx, token); err != nil {
		t.Fatalf("当前会话不应撤销：%v", err)
	}
	if _, _, err := s.Login(ctx, testPassword, ""); !errors.Is(err, ErrCredentials) {
		t.Fatalf("旧密码仍有效：%v", err)
	}
	newSess, newToken, err := s.Login(ctx, "test-password-2", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Logout(ctx, newSess); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Session(ctx, newToken); !errors.Is(err, ErrSession) {
		t.Fatalf("注销会话仍有效：%v", err)
	}
	now = sess.ExpiresAt
	if _, err := s.Session(ctx, token); !errors.Is(err, ErrSession) {
		t.Fatalf("过期会话仍有效：%v", err)
	}
}

func TestTOTPSetupReplayAndDisable(t *testing.T) {
	s, db := testService(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0).UTC()
	s.now = func() time.Time { return now }
	owner, ownerToken, err := s.Setup(ctx, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	other, otherToken, err := s.Login(ctx, testPassword, "")
	if err != nil {
		t.Fatal(err)
	}
	setup, err := s.PrepareTOTP(ctx, owner)
	if err != nil || !strings.HasPrefix(setup.OTPAuthURI, "otpauth://totp/") {
		t.Fatalf("无法创建 TOTP 设置：%v", err)
	}
	state, err := db.AuthState(ctx)
	if err != nil || len(state.PendingTOTP) == 0 || strings.Contains(string(state.PendingTOTP), setup.Secret) || len(state.TOTP) != 0 {
		t.Fatalf("待确认 TOTP 没有隔离或加密：%v", err)
	}
	code, err := totp.GenerateCode(setup.Secret, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.EnableTOTP(ctx, other, code); !errors.Is(err, ErrTOTPCode) {
		t.Fatalf("其他会话竟可确认：%v", err)
	}
	if err := s.EnableTOTP(ctx, owner, "invalid"); !errors.Is(err, ErrTOTPCode) {
		t.Fatalf("错误验证码未被拒绝：%v", err)
	}
	if err := s.EnableTOTP(ctx, owner, code); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Session(ctx, otherToken); !errors.Is(err, ErrSession) {
		t.Fatalf("启用前的其他会话仍有效：%v", err)
	}
	owner, err = s.Session(ctx, ownerToken)
	if err != nil || !owner.TOTPEnabled {
		t.Fatalf("未显示 TOTP 已开启：%v", err)
	}
	if _, _, err := s.Login(ctx, testPassword, ""); !errors.Is(err, ErrCredentials) {
		t.Fatalf("缺少 TOTP 未被拒绝：%v", err)
	}
	// 先用固定密钥单元测试重放，再用一次新时间步验证服务登录。
	now = now.Add(time.Minute)
	code, err = totp.GenerateCode(setup.Secret, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Login(ctx, testPassword, code); err != nil {
		t.Fatal(err)
	}
	if err := s.DisableTOTP(ctx, owner, "wrong-password"); !errors.Is(err, ErrCredentials) {
		t.Fatalf("错误密码可以关闭 TOTP：%v", err)
	}
	if err := s.DisableTOTP(ctx, owner, testPassword); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Login(ctx, testPassword, ""); err != nil {
		t.Fatalf("关闭 TOTP 后未能登录：%v", err)
	}
}

func TestTOTPRejectsConsumedStep(t *testing.T) {
	const secret = "JBSWY3DPEHPK3PXP"
	now := time.Unix(1_800_000_000, 0)
	code, err := totp.GenerateCode(secret, now)
	if err != nil {
		t.Fatal(err)
	}
	current := now.Unix() / totpPeriod
	if step, ok := matchStep(secret, code, now, current-1); !ok || step != current {
		t.Fatal("未匹配有效时间步")
	}
	if _, ok := matchStep(secret, code, now, current); ok {
		t.Fatal("已消费验证码还能重放")
	}
}
