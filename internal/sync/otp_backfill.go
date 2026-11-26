package sync

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"smail/internal/mailtext"
	"smail/internal/otp"
	"smail/internal/settings"
	"smail/internal/store"
)

const otpBackfillMarker = "otpBackfillV2"

func (m *Manager) runOTPBackfill(repo store.OTPBackfillRepository) {
	// 让启动时的前台请求及初次同步先行。回填不占用任何 IMAP 槽。
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-timer.C:
		}
		done, err := m.backfillOTP(m.ctx, repo)
		if done {
			return
		}
		if err != nil && m.ctx.Err() == nil {
			m.log.Warn("验证码回填未完成，将稍后重试")
		}
		timer.Reset(time.Minute)
	}
}

func (m *Manager) backfillOTP(ctx context.Context, repo store.OTPBackfillRepository) (bool, error) {
	if _, err := m.repo.Setting(ctx, otpBackfillMarker); err == nil {
		return true, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return false, err
	}
	prefs, err := settings.Read(ctx, m.repo)
	if err != nil || !prefs.OTPExtraction {
		return false, err
	}
	before := time.Now().Add(time.Microsecond)
	cutoff := before.Add(-30 * 24 * time.Hour)
	id := ""
	for {
		rows, err := repo.OTPBackfillBatch(ctx, cutoff, before, id, 8)
		if err != nil {
			return false, err
		}
		if len(rows) == 0 {
			err := m.repo.SetSetting(ctx, otpBackfillMarker, json.RawMessage(`true`))
			return err == nil, err
		}
		for _, row := range rows {
			text := row.PlainBody()
			if !row.BodyFetched {
				text = mailtext.UnquotedSummary(row.Snippet)
			}
			found, _ := otp.ExtractParts(row.Subject, text, row.HTML, row.ReceiptTime())
			if found != nil || row.OTP != nil {
				if err := repo.SaveBackfillOTP(ctx, row, found); err != nil {
					return false, err
				}
			}
			before, id = row.ReceiptTime(), row.ID
			// 每封信单独借用 SQLite 连接，申请下一次前留出前台调度窗口。
			select {
			case <-ctx.Done():
				return false, ctx.Err()
			case <-time.After(15 * time.Millisecond):
			}
		}
	}
}
