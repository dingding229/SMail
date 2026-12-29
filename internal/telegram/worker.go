package telegram

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"html"
	"log/slog"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"smail/internal/mailtext"
	"smail/internal/settings"
	"smail/internal/store"
	mailsync "smail/internal/sync"
)

// Notify 只写入本地引用；不读正文、不拨号，保持同步事件处理有界。
func (s *Service) Notify(parent context.Context, e mailsync.Event) {
	if e.Kind == mailsync.PreviewChanged {
		s.signal()
		return
	}
	if e.Kind != mailsync.NewMail || !e.LiveInbox {
		return
	}
	ctx, cancel := context.WithTimeout(parent, time.Second)
	defer cancel()
	s.mu.Lock()
	defer s.mu.Unlock()
	st, now := s.st, s.clock().UTC()
	if !st.Enabled || st.Binding == nil || !st.permits(e.AccountID) || st.Quiet.active(now) || !e.ReceivedAt.IsZero() && st.Quiet.active(e.ReceivedAt) {
		return
	}
	if s.repo.QueueTelegram(ctx, store.TelegramJob{MessageID: e.MessageID, Binding: st.BindingID, CreatedAt: now, NextAt: now}) == nil {
		s.signal()
	}
}

// Run 每个 Token/代理配置只有一套轮询与发送循环，取消旧请求后再启动新循环。
func (s *Service) Run(ctx context.Context, log *slog.Logger) {
	defer s.actionGroup.Wait()
	for ctx.Err() == nil {
		s.mu.Lock()
		st, changed := s.st, s.changed
		s.mu.Unlock()
		if !st.Enabled || len(st.Token) == 0 {
			select {
			case <-ctx.Done():
				return
			case <-changed:
				continue
			}
		}
		bot, err := s.bot(st)
		if err != nil {
			if log != nil {
				log.Warn("无法初始化 Telegram 工作循环")
			}
			select {
			case <-ctx.Done():
				return
			case <-changed:
				continue
			}
		}
		generation, cancel := context.WithCancel(ctx)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); s.poll(generation, bot, changed) }()
		go func() { defer wg.Done(); s.deliver(generation, bot, changed) }()
		select {
		case <-ctx.Done():
		case <-changed:
		}
		cancel()
		wg.Wait()
		bot.http.CloseIdleConnections()
	}
}

func retryDelay(err error, attempt, minSeconds int) time.Duration {
	var p *Problem
	if errors.As(err, &p) && p.RetryAfter > 0 {
		return time.Duration(p.RetryAfter) * time.Second
	}
	return time.Duration(max(minSeconds, min(300, 1<<min(attempt, 9)))) * time.Second
}
func (s *Service) poll(ctx context.Context, bot *botClient, changed <-chan struct{}) {
	failures := 0
	for ctx.Err() == nil {
		if !bot.pause(ctx) {
			return
		}
		st := s.snapshot()
		// Telegram 在长时间无更新后可能重置 update_id；旧更新至多保留一天。
		if !st.OffsetAt.IsZero() && s.clock().UTC().Sub(st.OffsetAt) > 6*24*time.Hour {
			st.Offset = 0
		}
		var events []tgUpdate
		err := bot.call(ctx, "getUpdates", map[string]any{"timeout": 25, "limit": 30, "offset": st.Offset, "allowed_updates": []string{"message", "callback_query"}}, &events)
		if err != nil {
			failures++
			if !wait(ctx, retryDelay(err, failures, 2)) {
				return
			}
			continue
		}
		failures = 0
		sort.Slice(events, func(i, j int) bool { return events[i].ID < events[j].ID })
		for _, e := range events {
			if ctx.Err() != nil {
				return
			}
			if e.ID < st.Offset || e.ID < 0 || e.ID >= 1<<62 {
				continue
			}
			select {
			case <-changed:
				return
			default:
			}
			s.handle(ctx, bot, e, changed)
			s.mu.Lock()
			if s.changed != changed {
				s.mu.Unlock()
				return
			}
			next := s.st
			next.Offset = e.ID + 1
			next.OffsetAt = s.clock().UTC()
			err = s.save(ctx, next, false, false, false)
			s.mu.Unlock()
			if err != nil {
				wait(ctx, time.Second)
				break
			}
			st.Offset = next.Offset
		}
		// 长轮询成功但无事件时留出少量间隔，防止异常代理造成忙循环。
		if len(events) == 0 && !wait(ctx, 250*time.Millisecond) {
			return
		}
	}
}
func privateChat(chat tgChat, from tgUser) bool {
	return chat.Kind == "private" && chat.ID > 0 && from.ID == chat.ID && !from.Bot
}
func boundChat(st state, chat tgChat, from tgUser) bool {
	return st.Binding != nil && privateChat(chat, from) && st.Binding.ChatID == strconv.FormatInt(chat.ID, 10)
}

func (s *Service) acceptCode(ctx context.Context, message tgMessage, code string, changed <-chan struct{}) (state, bool) {
	if !privateChat(message.Chat, message.From) || len(code) != 24 {
		return state{}, false
	}
	hash := sha256.Sum256([]byte(code))
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.st
	now := s.clock().UTC()
	if s.changed != changed || !next.Enabled || !now.Before(next.CodeExpires) || subtle.ConstantTimeCompare(next.CodeHash, hash[:]) != 1 {
		return state{}, false
	}
	id, err := newNonce()
	if err != nil {
		return state{}, false
	}
	title := strings.TrimSpace(strings.Join([]string{message.Chat.First, message.Chat.Last}, " "))
	if title == "" {
		title = message.Chat.Title
	}
	if title == "" {
		title = message.Chat.Username
	}
	if title == "" {
		title = "Telegram 私聊"
	}
	next.Binding = &Binding{ChatID: strconv.FormatInt(message.Chat.ID, 10), Title: mailtext.RunePrefix(title, 128), BoundAt: now}
	next.BindingID = id
	next.CodeHash = nil
	next.CodeExpires = time.Time{}
	return next, s.save(ctx, next, true, true, false) == nil
}
func (s *Service) handle(ctx context.Context, b *botClient, e tgUpdate, changed <-chan struct{}) {
	if e.Callback != nil {
		s.callback(ctx, b, *e.Callback, changed)
		return
	}
	if e.Message == nil || len(e.Message.Text) > 512 || !privateChat(e.Message.Chat, e.Message.From) {
		return
	}
	text := strings.Fields(e.Message.Text)
	if len(text) == 0 {
		return
	}
	st := s.snapshot()
	command, suffix, mention := strings.Cut(text[0], "@")
	if mention && !strings.EqualFold(suffix, st.BotUsername) {
		return
	}
	switch command {
	case "/start":
		if len(text) != 2 {
			return
		}
		next, ok := s.acceptCode(ctx, *e.Message, text[1], changed)
		if !ok {
			return
		}
		s.controlReply(ctx, b, next, changed, e.Message.Chat.ID, "已绑定 SMail。发送 /stop 可解绑。")
	case "/stop":
		if len(text) != 1 || !boundChat(st, e.Message.Chat, e.Message.From) {
			return
		}
		if s.clearBinding(ctx, st.BindingID) == nil {
			s.controlReply(ctx, b, st, changed, e.Message.Chat.ID, "已解绑 SMail，并清空待发通知。")
		}
	}
}
func (s *Service) controlReply(ctx context.Context, b *botClient, st state, changed <-chan struct{}, id int64, text string) {
	// 命令确认与邮件通知共用发送限速；轮询不等待网络发送。
	if !s.beginAction(actionKey{"", "control" + strconv.FormatInt(id, 10)}) {
		return
	}
	go func() {
		key := actionKey{"", "control" + strconv.FormatInt(id, 10)}
		defer s.finishAction(key)
		work, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		_ = s.send(work, b, changed, "", nil, outgoing{ChatID: id, Text: text})
	}()
}
func (s *Service) deliver(ctx context.Context, b *botClient, changed <-chan struct{}) {
	for ctx.Err() == nil {
		st := s.snapshot()
		if st.Binding != nil && !st.Quiet.active(s.clock().UTC()) && s.deliverOne(ctx, b, changed) {
			continue
		}
		timer := time.NewTimer(time.Second)
		select {
		case <-ctx.Done():
		case <-s.wake:
		case <-timer.C:
		}
		timer.Stop()
	}
}
func (s *Service) eligible(st state, j store.TelegramJob, m store.Message, now time.Time) bool {
	return st.Enabled && st.Binding != nil && j.Binding == st.BindingID && m.FolderRole == store.RoleInbox && !m.Flags.Draft && st.permits(m.AccountID) && !st.Quiet.active(m.ReceiptTime()) && j.CreatedAt.Add(24*time.Hour).After(now)
}
func (s *Service) deliverOne(ctx context.Context, b *botClient, changed <-chan struct{}) bool {
	now := s.clock().UTC()
	j, err := s.repo.NextTelegram(ctx, now)
	if err != nil {
		return false
	}
	m, err := s.repo.TelegramMail(ctx, j.MessageID)
	st := s.snapshot()
	if errors.Is(err, store.ErrNotFound) || err == nil && !s.eligible(st, j, m, now) {
		return s.repo.AdvanceTelegram(ctx, j, true) == nil
	}
	if err != nil {
		return false
	}
	account, err := s.repo.Account(ctx, m.AccountID)
	if errors.Is(err, store.ErrNotFound) || err == nil && !account.Enabled {
		return s.repo.AdvanceTelegram(ctx, j, true) == nil
	}
	if err != nil {
		return false
	}

	if !m.SnippetReady && now.Sub(j.CreatedAt) < 45*time.Second {
		j.NextAt = now.Add(time.Second)
		return s.repo.AdvanceTelegram(ctx, j, false) == nil
	}
	prefs, err := settings.Read(ctx, s.repo)
	if err != nil {
		return false
	}
	var tr, ai bool
	if s.lang != nil {
		t, err1 := s.lang.Settings().Translation(ctx)
		a, err2 := s.lang.Settings().AI(ctx)
		if err1 != nil || err2 != nil {
			return false
		}
		ai = a.Enabled
		tr = len(t.EnabledEngines) > 0
	}
	reference := ""
	if tr || ai {
		// 与解绑序列化，避免撤销后旧绑定再次写入引用。
		s.mu.Lock()
		if s.changed != changed || s.st.BindingID != j.Binding {
			s.mu.Unlock()
			return false
		}
		nonce, e := newNonce()
		if e == nil {
			reference, e = s.repo.SaveTelegramCallback(ctx, nonce, m.ID, j.Binding, now.Add(7*24*time.Hour), now)
		}
		s.mu.Unlock()
		if e != nil {
			return false
		}
	}
	id, err := strconv.ParseInt(st.Binding.ChatID, 10, 64)
	if err != nil {
		return false
	}
	out := s.preview(m, id, reference, j.Binding, prefs.OTPExtraction, tr, ai, now)
	check := func(latest state) error {
		now := s.clock().UTC()
		if !s.eligible(latest, j, m, now) {
			return errStaleDelivery
		}
		if latest.Quiet.active(now) {
			return errQuietDelivery
		}
		return nil
	}
	err = s.send(ctx, b, changed, j.Binding, check, out)
	if ctx.Err() != nil {
		return false
	}
	if err == nil || err == ErrBotRejected || errors.Is(err, errStaleDelivery) {
		return s.repo.AdvanceTelegram(ctx, j, true) == nil
	}
	if errors.Is(err, errQuietDelivery) {
		j.NextAt = s.clock().UTC().Add(time.Second)
		return s.repo.AdvanceTelegram(ctx, j, false) == nil
	}
	j.Attempts++
	delay := retryDelay(err, j.Attempts, 2)
	if err == ErrBotAuth || err == ErrBlocked {
		delay = 5 * time.Minute
	}
	j.NextAt = s.clock().UTC().Add(delay)
	return s.repo.AdvanceTelegram(ctx, j, false) == nil
}

//lint:ignore ST1005 Telegram 是产品名称；保留现有错误文本。
var errStaleDelivery = errors.New("Telegram 通知已撤销")

//lint:ignore ST1005 Telegram 是产品名称；保留现有错误文本。
var errQuietDelivery = errors.New("Telegram 通知等待免打扰时段结束")

func (s *Service) send(ctx context.Context, b *botClient, changed <-chan struct{}, binding string, check func(state) error, out outgoing) error {
	// 事务式保留单个发送时隙，重启仍保留最后一个时隙及 429 的退避截止。
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		s.mu.Lock()
		st := s.st
		now := s.clock().UTC()
		if s.changed != changed || !st.Enabled || binding != "" && st.BindingID != binding {
			s.mu.Unlock()
			return errStaleDelivery
		}
		if check != nil {
			if err := check(st); err != nil {
				s.mu.Unlock()
				return err
			}
		}
		if st.NextSend.After(now) {
			d := st.NextSend.Sub(now)
			s.mu.Unlock()
			if !wait(ctx, d) {
				return ctx.Err()
			}
			continue
		}
		st.NextSend = now.Add(time.Second)
		// 绑定撤销时取消正在发送的请求。
		validity := s.bindingDone
		if err := s.save(ctx, st, false, false, false); err != nil {
			s.mu.Unlock()
			return err
		}
		s.mu.Unlock()
		work, cancel := context.WithCancel(ctx)
		if binding != "" {
			go func() {
				select {
				case <-validity:
					cancel()
				case <-work.Done():
				}
			}()
		}
		out.LinkPreview = map[string]bool{"is_disabled": true}
		err := b.call(work, "sendMessage", out, nil)
		cancel()
		var p *Problem
		if errors.As(err, &p) && p.RetryAfter > 0 {
			s.mu.Lock()
			if s.changed == changed {
				next := s.st
				until := s.clock().UTC().Add(time.Duration(p.RetryAfter) * time.Second)
				if next.NextSend.Before(until) {
					next.NextSend = until
					_ = s.save(ctx, next, false, false, false)
				}
			}
			s.mu.Unlock()
		}
		return err
	}
}

func (s *Service) preview(m store.Message, chat int64, reference, binding string, otpEnabled, tr, ai bool, now time.Time) outgoing {
	sender := m.From.Address
	if m.From.Name != "" {
		sender = m.From.Name + " <" + m.From.Address + ">"
	}
	excerpt := m.NotificationPreview
	if excerpt == "" {
		excerpt = m.Snippet
	}
	text := "<b>发件人</b>：" + html.EscapeString(mailtext.RunePrefix(sender, 320)) + "\n<b>主题</b>：" + html.EscapeString(mailtext.RunePrefix(m.Subject, 480))
	if excerpt != "" {
		text += "\n" + html.EscapeString(mailtext.RunePrefix(excerpt, 300))
	}
	rows := [][]button{}
	if code := m.VisibleOTP(otpEnabled); code != nil && code.ExpiresAt.After(now) && len(code.Code) >= 4 && len(code.Code) <= 10 {
		text += "\n<b>验证码</b>：<code>" + html.EscapeString(code.Code) + "</code>"
		rows = append(rows, []button{{Text: "📋 复制验证码 " + code.Code, Copy: &buttonCopy{code.Code}}})
	}
	row := []button{}
	if tr && reference != "" {
		row = append(row, button{Text: "🌐 翻译", Callback: s.callbackData("t", reference, binding)})
	}
	if ai && reference != "" {
		row = append(row, button{Text: "✨ AI 总结", Callback: s.callbackData("s", reference, binding)})
	}
	if len(row) > 0 {
		rows = append(rows, row)
	}
	if s.webApp() {
		u := s.base.ResolveReference(&url.URL{Path: "/tma/mail/" + m.ID})
		rows = append(rows, []button{{Text: "📬 打开邮件", WebApp: &buttonURL{u.String()}}})
	}
	out := outgoing{ChatID: chat, Text: text, ParseMode: "HTML"}
	if len(rows) > 0 {
		out.Keyboard = &keyboard{rows}
	}
	return out
}
