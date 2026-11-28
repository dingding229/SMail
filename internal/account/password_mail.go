package account

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net/mail"
	"strings"
	"time"

	"smail/internal/store"
)

func (s *Service) notificationAccounts(ctx context.Context, preferred string) []store.Account {
	items, err := s.repo.Accounts(ctx)
	if err != nil {
		return nil
	}
	out := make([]store.Account, 0, len(items))
	for _, a := range items {
		if !a.Enabled || a.SMTP.Host == "" || a.SMTP.Port <= 0 || a.SyncAuthBlocked || len(a.SealedCredentials) == 0 || preferred != "" && a.ID != preferred {
			continue
		}
		out = append(out, a)
	}
	return out
}
func (s *Service) Available(ctx context.Context, preferred string) bool {
	return len(s.notificationAccounts(ctx, preferred)) != 0
}
func (s *Service) SendReset(ctx context.Context, st store.AuthState, code string) error {
	for _, a := range s.notificationAccounts(ctx, st.NotifyAccountID) {
		if s.sendReset(ctx, a, st.Email, code) == nil {
			return nil
		}
		if ctx.Err() != nil {
			break
		}
	}
	return errors.New("没有可用的系统通知发信账户或邮件发送失败")
}
func (s *Service) sendReset(ctx context.Context, a store.Account, email, code string) error {
	c, err := s.OpenSMTP(ctx, a)
	if err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	defer c.Close()
	if err = c.Mail(a.Email, nil); err != nil {
		return err
	}
	if err = c.Rcpt(email, nil); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	from, to := (&mail.Address{Address: a.Email}).String(), (&mail.Address{Address: email}).String()
	body := "您的 SMail 密码重置验证码：" + code + "\r\n验证码 10 分钟内有效。如果不是您本人操作，请忽略本邮件。\r\n"
	encoded := base64.StdEncoding.EncodeToString([]byte(body))
	var b strings.Builder
	for len(encoded) > 76 {
		b.WriteString(encoded[:76] + "\r\n")
		encoded = encoded[76:]
	}
	b.WriteString(encoded + "\r\n")
	_, err = fmt.Fprintf(w, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: base64\r\n\r\n%s", from, to, mime.BEncoding.Encode("UTF-8", "SMail 密码重置验证码"), time.Now().UTC().Format(time.RFC1123Z), b.String())
	if err != nil {
		return err
	}
	return w.Close()
}
