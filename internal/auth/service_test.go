package auth

import (
	"context"
	"database/sql"
	"errors"
	"os"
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
	if err := db.SaveInstallHash(context.Background(), InstallDigest("fixture-key")); err != nil {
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
	if _, _, err := s.Setup(ctx, "fixture-key", "admin", "short", "admin@example.invalid"); !errors.Is(err, ErrPassword) {
		t.Fatalf("短密码未被拒绝：%v", err)
	}
	sess, token, err := s.Setup(ctx, "fixture-key", "admin", testPassword, "admin@example.invalid")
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
	if _, _, err := s.Setup(ctx, "fixture-key", "admin", testPassword, "admin@example.invalid"); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("重复初始化未被拒绝：%v", err)
	}
	if _, _, err := s.Login(ctx, "ADMIN", "wrong-password", ""); !errors.Is(err, ErrCredentials) {
		t.Fatalf("错误密码未被拒绝：%v", err)
	}
	other, otherToken, err := s.Login(ctx, "ADMIN", testPassword, "")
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
	if _, _, err := s.Login(ctx, "ADMIN", testPassword, ""); !errors.Is(err, ErrCredentials) {
		t.Fatalf("旧密码仍有效：%v", err)
	}
	newSess, newToken, err := s.Login(ctx, "ADMIN", "test-password-2", "")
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
	owner, ownerToken, err := s.Setup(ctx, "fixture-key", "admin", testPassword, "admin@example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	other, otherToken, err := s.Login(ctx, "ADMIN", testPassword, "")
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
	if _, _, err := s.Login(ctx, "ADMIN", testPassword, ""); !errors.Is(err, ErrCredentials) {
		t.Fatalf("缺少 TOTP 未被拒绝：%v", err)
	}
	// 先用固定密钥单元测试重放，再用一次新时间步验证服务登录。
	now = now.Add(time.Minute)
	code, err = totp.GenerateCode(setup.Secret, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Login(ctx, "ADMIN", testPassword, code); err != nil {
		t.Fatal(err)
	}
	if err := s.DisableTOTP(ctx, owner, "wrong-password"); !errors.Is(err, ErrCurrentPassword) {
		t.Fatalf("错误密码可以关闭 TOTP：%v", err)
	}
	if err := s.DisableTOTP(ctx, owner, testPassword); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Login(ctx, "ADMIN", testPassword, ""); err != nil {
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

func TestInstallProfileAndResetLifecycle(t *testing.T) {
	s, db := testService(t)
	ctx := context.Background()
	dir := t.TempDir()
	key, err := s.PrepareInstall(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := s.PrepareInstall(ctx, dir)
	if err != nil || saved != key {
		t.Fatal("启动未复用安装 Key")
	}
	if _, _, err = s.Setup(ctx, "wrong", "fixture", testPassword, "owner@example.invalid"); !errors.Is(err, ErrInstall) {
		t.Fatal("错误安装 Key 未拒绝")
	}
	_, token, err := s.Setup(ctx, key, "Fixture", testPassword, "owner@example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(dir, InstallFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("成功安装后明文文件未删除")
	}
	if _, err = db.InstallHash(ctx); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("成功安装后摘要未作废")
	}
	if _, _, err = s.Setup(ctx, key, "Fixture", testPassword, "owner@example.invalid"); !errors.Is(err, store.ErrConflict) {
		t.Fatal("重复初始化未拒绝")
	}
	if _, _, err = s.Login(ctx, "Unknown", testPassword, ""); !errors.Is(err, ErrCredentials) {
		t.Fatal("未知用户名未统一凭据错误")
	}
	st, err := s.State(ctx)
	if err != nil {
		t.Fatal(err)
	}
	when := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return when }
	first, err := s.NewReset(ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.NewReset(ctx, st)
	if err != nil || first == second {
		t.Fatal("发新码没有替换旧码")
	}
	if err = s.ConfirmReset(ctx, "fixture", first, "reset-lifecycle-password"); !errors.Is(err, ErrReset) {
		t.Fatal("旧码仍有效")
	}
	for range 4 {
		if err = s.ConfirmReset(ctx, "fixture", "not-a-code", "reset-lifecycle-password"); !errors.Is(err, ErrReset) {
			t.Fatal("接受错误验证码")
		}
	}
	if err = s.ConfirmReset(ctx, "fixture", second, "reset-lifecycle-password"); !errors.Is(err, ErrReset) {
		t.Fatal("接受超过次数的验证码")
	}
	third, err := s.NewReset(ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	when = when.Add(10 * time.Minute)
	if err = s.ConfirmReset(ctx, "fixture", third, "reset-lifecycle-password"); !errors.Is(err, ErrReset) {
		t.Fatal("接受过期验证码")
	}
	// 会话的创建使用同一测试时钟，确保之后的失效不是由于自然到期。
	_, token, err = s.Login(ctx, "fixture", testPassword, "")
	if err != nil {
		t.Fatal(err)
	}
	sess, other, err := s.Login(ctx, "FIXTURE", testPassword, "")
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return when }
	fourth, err := s.NewReset(ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ConfirmReset(ctx, "OWNER@example.invalid", fourth, "reset-lifecycle-password"); err != nil {
		t.Fatal(err)
	}
	for _, old := range []string{token, other} {
		if _, err = s.Session(ctx, old); !errors.Is(err, ErrSession) {
			t.Fatal("重置未注销所有会话")
		}
	}
	if sess.CSRFToken == "" {
		t.Fatal("测试会话未建立")
	}
	if _, _, err = s.Login(ctx, "fixture", "reset-lifecycle-password", ""); err != nil {
		t.Fatal(err)
	}
}

func TestLegacyProfileMigrationAndTOTPReset(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")
	sqlDB, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := hashPassword(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	_, err = sqlDB.Exec(`CREATE TABLE auth_state(id INTEGER PRIMARY KEY,revision INTEGER,password_hash TEXT,totp BLOB,pending_totp BLOB,pending_owner BLOB,pending_until INTEGER NOT NULL DEFAULT 0,last_totp_step INTEGER NOT NULL DEFAULT -1);
 CREATE TABLE sessions(token_hash BLOB PRIMARY KEY,created_at INTEGER,expires_at INTEGER); PRAGMA user_version=12;`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = sqlDB.Exec(`INSERT INTO auth_state(id,revision,password_hash) VALUES (1,1,?)`, hash); err != nil {
		t.Fatal(err)
	}
	_ = sqlDB.Close()
	db, err := sqlite.New(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	key := [32]byte{1}
	cipher, err := crypto.New(key)
	if err != nil {
		t.Fatal(err)
	}
	s := New(db, cipher, key, time.Hour)
	state, err := s.State(ctx)
	if err != nil || state.Username != "admin" || state.Email != "" {
		t.Fatal("旧实例未迁移到 admin 和空邮箱")
	}
	sess, oldToken, err := s.Login(ctx, "ADMIN", testPassword, "")
	if err != nil {
		t.Fatal(err)
	}
	const secret = "JBSWY3DPEHPK3PXP"
	state.TOTP, err = cipher.Seal([]byte(secret), totpPurpose)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.SaveAuth(ctx, state, sess.record, s.now(), store.KeepSessions); err != nil {
		t.Fatal(err)
	}
	state, err = s.State(ctx)
	if err != nil {
		t.Fatal(err)
	}
	reset, err := s.NewReset(ctx, state)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ConfirmReset(ctx, "admin", reset, "legacy-new-password"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Session(ctx, oldToken); !errors.Is(err, ErrSession) {
		t.Fatal("旧会话未撤销")
	}
	if _, _, err = s.Login(ctx, "admin", "legacy-new-password", ""); !errors.Is(err, ErrCredentials) {
		t.Fatal("找回密码清除了 TOTP")
	}
	code, err := totp.GenerateCodeCustom(secret, s.now(), totpOptions)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.Login(ctx, "admin", "legacy-new-password", code); err != nil {
		t.Fatal(err)
	}
}
