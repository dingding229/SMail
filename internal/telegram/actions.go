package telegram

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"time"
	"unicode/utf16"

	"smail/internal/mailintel"
	"smail/internal/mailtext"
	"smail/internal/store"
)

type actionKey struct{ binding, action string }

func (s *Service) beginAction(key actionKey) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.jobs[key]; ok || len(s.jobs) >= 8 {
		return false
	}
	s.jobs[key] = struct{}{}
	s.actionGroup.Add(1)
	return true
}
func (s *Service) finishAction(key actionKey) {
	s.mu.Lock()
	delete(s.jobs, key)
	s.mu.Unlock()
	s.actionGroup.Done()
}
func (s *Service) mac(purpose string, payload []byte) []byte {
	k := hmac.New(sha256.New, s.root[:])
	k.Write([]byte("smail/telegram/" + purpose + "/v1"))
	h := hmac.New(sha256.New, k.Sum(nil))
	h.Write(payload)
	return h.Sum(nil)
}
func (s *Service) callbackData(kind, ref, binding string) string {
	msg := kind + "." + ref
	tag := s.mac("callback", []byte(binding+"\x00"+msg))[:12]
	return msg + "." + base64.RawURLEncoding.EncodeToString(tag)
}
func (s *Service) readCallback(data, binding string) (string, string, bool) {
	parts := strings.Split(data, ".")
	if len(data) > 64 || len(parts) != 3 || len(parts[1]) != 24 || len(parts[2]) != 16 || parts[0] != "t" && parts[0] != "s" {
		return "", "", false
	}
	if !hmac.Equal([]byte(data), []byte(s.callbackData(parts[0], parts[1], binding))) {
		return "", "", false
	}
	return parts[0], parts[1], true
}
func (s *Service) callback(ctx context.Context, b *botClient, q tgCallback, changed <-chan struct{}) {
	if q.ID == "" || len(q.ID) > 256 {
		return
	}
	answer := func(text string) {
		ack, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		// 即使身份或签名不匹配，也应答以停止 Telegram 客户端的进度指示。
		_ = b.call(ack, "answerCallbackQuery", map[string]any{"callback_query_id": q.ID, "text": text}, nil)
	}
	s.mu.Lock()
	st, validity := s.st, s.bindingDone
	s.mu.Unlock()
	if !st.Enabled || q.Message == nil || q.Message.ID <= 0 || !boundChat(st, q.Message.Chat, q.From) {
		answer("")
		return
	}
	action, ref, ok := s.readCallback(q.Data, st.BindingID)
	if !ok {
		answer("此按钮无效或已过期")
		return
	}
	id, err := s.repo.TelegramCallback(ctx, ref, st.BindingID, s.clock().UTC())
	if err != nil {
		answer("邮件或按钮已失效")
		return
	}
	key := actionKey{st.BindingID, action + ":" + id}
	if !s.beginAction(key) {
		answer("已有请求正在处理，请稍后再试")
		return
	}
	progress := "正在翻译…"
	if action == "s" {
		progress = "正在总结…"
	}
	answer(progress)
	go func() {
		defer s.finishAction(key)
		work, cancel := context.WithTimeout(ctx, 3*time.Minute)
		defer cancel()
		go func() {
			select {
			case <-work.Done():
			case <-validity:
				cancel()
			}
		}()
		text, truncated, err := s.action(work, id, action)
		if err != nil {
			text = "暂时无法完成操作，请稍后重试。"
			var p *mailintel.Failure
			if errors.As(err, &p) {
				text = p.Message
			} else if errors.Is(err, store.ErrNotFound) {
				text = "邮件已经删除或移动。"
			}
		}
		out := outgoing{ChatID: q.Message.Chat.ID, Text: limitReply(text, truncated), Reply: &replyTo{q.Message.ID}}
		for attempt := 0; attempt < 3; attempt++ {
			err = s.send(work, b, changed, st.BindingID, nil, out)
			var p *Problem
			if err == nil || !errors.As(err, &p) || p.RetryAfter == 0 || p.RetryAfter > 60 || work.Err() != nil {
				break
			}
		}
	}()
}

func (s *Service) action(ctx context.Context, id, action string) (string, bool, error) {
	if s.lang == nil {
		return "", false, mailintel.ErrAIUnavailable
	}
	m, err := s.repo.Message(ctx, id)
	if err != nil {
		return "", false, err
	}
	if !m.BodyFetched && s.fetch != nil {
		m, err = s.fetch(ctx, id)
		if err != nil {
			return "", false, err
		}
	}
	language, err := currentLanguage(ctx, s.repo)
	if err != nil {
		return "", false, err
	}
	if action == "t" {
		out, err := s.lang.Translate(ctx, m, "auto", "", language)
		if err != nil {
			return "", false, err
		}
		text := out.Text
		// 复用主站缓存；Telegram 回复只展示纯文本，不发送 HTML。
		if out.HTML != "" {
			text = mailtext.HTML(out.HTML, 48<<10)
		}
		return "翻译：" + out.Subject + "\n\n" + strings.TrimSpace(text), out.Truncated, nil
	}
	out, err := s.lang.Summarize(ctx, m, language, false)
	if err != nil {
		return "", false, err
	}
	var text strings.Builder
	text.WriteString(out.Summary)
	for _, p := range out.KeyPoints {
		text.WriteString("\n• ")
		text.WriteString(p)
	}
	return text.String(), out.Truncated, nil
}

func limitReply(text string, truncated bool) string {
	const suffix = "\n\n（内容已截断）"
	// 用 UTF-16 单元保守计算，确保包含补充平面字符时仍不超过 Telegram 限制。
	end, used := len(text), 0
	for i, r := range text {
		used += utf16.RuneLen(r)
		if used > 4096 {
			end = i
			truncated = true
			break
		}
	}
	if !truncated {
		return text
	}
	budget := 4096 - len([]rune(suffix))
	used = 0
	for i, r := range text[:end] {
		used += utf16.RuneLen(r)
		if used > budget {
			end = i
			break
		}
	}
	return strings.TrimSpace(text[:end]) + suffix
}
