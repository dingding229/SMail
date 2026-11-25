package account

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"sync/atomic"
	"testing"

	"smail/internal/crypto"
	"smail/internal/mail/transport"
	"smail/internal/store"
	"smail/internal/store/sqlite"
)

func infoString(s string) *string { return &s }

func TestAccountCredentialsAndConditionalRetest(t *testing.T) {
	ctx := context.Background()
	repo, err := sqlite.New(ctx, filepath.Join(t.TempDir(), "accounts.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	cipher, err := crypto.New([32]byte{9})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := LoadProviders()
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(repo, cipher, catalog, transport.Dialer{}, "test", slog.New(slog.NewTextHandler(io.Discard, nil)))
	var calls atomic.Int32
	check := func(_ context.Context, conf store.ServerConfig, cred transport.Credentials) error {
		calls.Add(1)
		if cred.Username == "" || (cred.Password != "first-fixture-pass" && cred.Password != "new-fixture-pass") {
			return transport.Classify(errors.New("仅测试：服务器响应包含 "+cred.Password), transport.AuthFailed)
		}
		return nil
	}
	var sawID atomic.Bool
	svc.checkIMAP = func(ctx context.Context, conf store.ServerConfig, cred transport.Credentials, sendID bool) error {
		sawID.Store(sendID)
		return check(ctx, conf, cred)
	}
	svc.checkSMTP = check
	input := Input{Email: "fixture@163.com", AuthType: "password", Password: "first-fixture-pass", Color: infoString("#1A2B3C"),
		IMAP: store.ServerConfig{Host: "imap.fixture.test", Port: 993, Security: "tls"}, SMTP: store.ServerConfig{Host: "smtp.fixture.test", Port: 465, Security: "tls"}}
	a, problem, err := svc.Create(ctx, input)
	if err != nil || problem != nil || a.ID == "" || a.Username != input.Email || a.Label != input.Email || calls.Load() != 2 || !sawID.Load() {
		t.Fatalf("无法创建预期账户：%v", err)
	}
	stored, err := svc.Get(ctx, a.ID)
	if err != nil || len(stored.SealedCredentials) == 0 || bytes.Contains(stored.SealedCredentials, []byte(input.Password)) {
		t.Fatalf("未加密存储账户密码：%v", err)
	}
	if _, err = cipher.Open(stored.SealedCredentials, credentialPurpose("different-account")); !errors.Is(err, crypto.ErrCiphertext) {
		t.Fatal("密文未绑定账户")
	}
	updated, problem, err := svc.Update(ctx, a.ID, Patch{Label: infoString("仅更新标签"), Color: infoString("#FFFFFF"), Password: infoString("")})
	if err != nil || problem != nil || calls.Load() != 2 || !bytes.Equal(updated.SealedCredentials, stored.SealedCredentials) {
		t.Fatalf("无连接变更时不应重新测试或更换密文：%v", err)
	}
	imap := input.IMAP
	imap.Port = 1993
	updated, problem, err = svc.Update(ctx, a.ID, Patch{IMAP: &imap})
	if err != nil || problem != nil || updated.IMAP.Port != 1993 || calls.Load() != 4 {
		t.Fatalf("服务器变更没有使用既有凭据重测：%v", err)
	}
	_, problem, err = svc.Update(ctx, a.ID, Patch{Password: infoString("wrong-fixture-pass"), Label: infoString("不应保存")})
	if err != nil || problem == nil || problem.OK || problem.IMAP.Code == nil || *problem.IMAP.Code != transport.AuthFailed {
		t.Fatalf("未报告认证失败：%v", err)
	}
	still, err := svc.Get(ctx, a.ID)
	if err != nil || still.Label != "仅更新标签" || !bytes.Equal(still.SealedCredentials, stored.SealedCredentials) {
		t.Fatalf("测试失败的修改不应保存：%v", err)
	}
	updated, problem, err = svc.Update(ctx, a.ID, Patch{Password: infoString("new-fixture-pass")})
	if err != nil || problem != nil || bytes.Equal(updated.SealedCredentials, stored.SealedCredentials) {
		t.Fatalf("新凭据未加密保存：%v", err)
	}
	if err := svc.Delete(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Get(ctx, a.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("账户未被删除：%v", err)
	}
}
