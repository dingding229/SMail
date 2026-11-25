package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"

	"smail/internal/store"
)

func contactKey(s string) string { return cases.Fold().String(norm.NFKC.String(strings.TrimSpace(s))) }

func contactGrams(address, name string) map[string]bool {
	keys := make(map[string]bool)
	for _, value := range []string{address, name} {
		runes := []rune(value)
		for i := range runes {
			for n := 1; n <= 3 && i+n <= len(runes); n++ {
				keys[string(runes[i:i+n])] = true
			}
		}
	}
	return keys
}

func (d *DB) RecordSentContacts(ctx context.Context, m store.Message) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := recordContacts(ctx, tx, m, store.RoleSent); err != nil {
		return err
	}
	return tx.Commit()
}

func recordContacts(ctx context.Context, tx *sql.Tx, m store.Message, role store.FolderRole) error {
	if m.Flags.Draft || role == store.RoleDrafts {
		return nil
	}
	key := strings.Trim(m.MessageIDHeader, " <>\t\r\n")
	if key == "" || len(key) > 512 {
		key = "local:" + m.ID
	} else {
		key = "mail:" + key
	}
	if key == "local:" {
		return nil
	}
	when := m.Date.UnixMicro()
	type correspondent struct {
		name, address string
		weight        int
	}
	people := make(map[string]correspondent)
	add := func(a store.Address, weight int) {
		address := strings.TrimSpace(a.Address)
		if len(address) > 320 || !strings.Contains(address, "@") || strings.IndexFunc(address, unicode.IsControl) >= 0 {
			return
		}
		p, err := mail.ParseAddress(address)
		if err != nil || p.Address != address || p.Name != "" {
			return
		}
		name := strings.TrimSpace(strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, a.Name))
		if len(name) > 512 || !utf8.ValidString(name) {
			name = ""
		}
		k := contactKey(address)
		old := people[k]
		if name == "" {
			name = old.name
		}
		people[k] = correspondent{name, address, max(weight, old.weight)}
	}
	add(m.From, 1)
	weight := 1
	if role == store.RoleSent {
		weight = 3
	}
	for _, group := range [][]store.Address{m.To, m.CC} {
		for _, a := range group {
			add(a, weight)
		}
	}
	for addr, p := range people {
		var oldWeight int
		err := tx.QueryRowContext(ctx, `SELECT weight FROM contact_observations WHERE account_id=? AND message_key=? AND address_key=?`, m.AccountID, key, addr).Scan(&oldWeight)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if oldWeight >= p.weight {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO contact_observations VALUES (?,?,?,?) ON CONFLICT DO UPDATE SET weight=excluded.weight`, m.AccountID, key, addr, p.weight); err != nil {
			return err
		}
		hit := 0
		if oldWeight == 0 {
			hit = 1
		}
		var oldName string
		var nameAt int64
		err = tx.QueryRowContext(ctx, `SELECT name_key,name_at FROM contacts WHERE account_id=? AND address_key=?`, m.AccountID, addr).Scan(&oldName, &nameAt)
		newRow := errors.Is(err, sql.ErrNoRows)
		if err != nil && !newRow {
			return err
		}
		nameKey := contactKey(p.name)
		replaceName := p.name != "" && (newRow || oldName == "" || when >= nameAt)
		if !replaceName {
			nameKey = oldName
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO contacts VALUES (?,?,?,?,?,?,?,?,?) ON CONFLICT DO UPDATE SET
			name=CASE WHEN ? THEN excluded.name ELSE contacts.name END,
			name_key=excluded.name_key,
			name_at=CASE WHEN ? THEN excluded.name_at ELSE contacts.name_at END,
			last_seen=max(contacts.last_seen,excluded.last_seen), hits=contacts.hits+excluded.hits, weight=contacts.weight+excluded.weight`,
			m.AccountID, addr, p.address, p.name, nameKey, whenIfNamed(p.name, when), when, hit, p.weight-oldWeight, replaceName, replaceName); err != nil {
			return err
		}
		if newRow || nameKey != oldName {
			if !newRow {
				if _, err := tx.ExecContext(ctx, `DELETE FROM contact_grams WHERE account_id=? AND address_key=?`, m.AccountID, addr); err != nil {
					return err
				}
			}
			// 一次写入一条联系人的所有词条，避免对每个字符单独执行 SQL。
			var keys []string
			for k := range contactGrams(addr, nameKey) {
				keys = append(keys, k)
			}
			raw, err := json.Marshal(keys)
			if err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, `INSERT INTO contact_grams SELECT value,?,? FROM json_each(?)`, m.AccountID, addr, string(raw)); err != nil {
				return err
			}
		}
	}
	return nil
}

func whenIfNamed(name string, when int64) int64 {
	if name == "" {
		return 0
	}
	return when
}

const contactQuery = `WITH matched AS (
 SELECT DISTINCT g.address_key FROM contact_grams g CROSS JOIN contacts c
 WHERE g.gram=? AND c.account_id=g.account_id AND c.address_key=g.address_key
 AND (instr(c.address_key,?)>0 OR instr(c.name_key,?)>0)
 AND g.address_key NOT IN (SELECT value FROM json_each(?))
), ranked AS (
 SELECT c.address_key,c.address,c.name,
 max(c.last_seen) OVER (PARTITION BY c.address_key) AS last_seen,
 sum(c.hits) OVER (PARTITION BY c.address_key) AS hits,
 sum(c.weight) OVER (PARTITION BY c.address_key) AS weight,
 row_number() OVER (PARTITION BY c.address_key ORDER BY (c.name<>'') DESC,c.name_at DESC,c.last_seen DESC,c.account_id) AS pos
 FROM matched CROSS JOIN contacts c ON c.address_key=matched.address_key
) SELECT name,address,last_seen,hits FROM ranked WHERE pos=1 ORDER BY last_seen DESC,weight DESC,hits DESC,address_key LIMIT ?`

func (d *DB) Contacts(ctx context.Context, q string, limit int) ([]store.Contact, error) {
	q = contactKey(q)
	if q == "" || len(q) > 2048 || strings.ContainsRune(q, 0) || limit < 1 || limit > 50 {
		return nil, store.ErrInvalid
	}
	rows, err := d.db.QueryContext(ctx, `SELECT json_extract(data,'$.Email') FROM accounts`)
	if err != nil {
		return nil, err
	}
	own, err := collect(rows, nil, func(row scanner) (string, error) {
		var email sql.NullString
		err := row.Scan(&email)
		return contactKey(email.String), err
	})
	if err != nil {
		return nil, err
	}
	excluded, err := json.Marshal(own)
	if err != nil {
		return nil, err
	}
	runes := []rune(q)
	rows, err = d.db.QueryContext(ctx, contactQuery, string(runes[:min(3, len(runes))]), q, q, string(excluded), limit)
	return collect(rows, err, func(row scanner) (c store.Contact, err error) {
		var seen int64
		err = row.Scan(&c.Name, &c.Address, &seen, &c.Count)
		c.LastSeenAt = time.UnixMicro(seen).UTC()
		return
	})
}

// 升级时分批回填已同步的邮件头；不把历史邮件正文读进内存。
func backfillContacts(ctx context.Context, tx *sql.Tx) error {
	type historical struct {
		rowID   int64
		message store.Message
		role    store.FolderRole
	}
	var after int64
	for {
		rows, err := tx.QueryContext(ctx, `SELECT m.rowid,json_remove(m.data,'$.Text','$.HTML','$.Snippet'),f.role
			FROM messages m JOIN folders f ON f.id=m.folder_id WHERE m.rowid>? ORDER BY m.rowid LIMIT 256`, after)
		items, err := collect(rows, err, func(row scanner) (h historical, err error) {
			var raw string
			if err = row.Scan(&h.rowID, &raw, &h.role); err == nil {
				err = json.Unmarshal([]byte(raw), &h.message)
			}
			return
		})
		if err != nil {
			return err
		}
		for _, item := range items {
			if err := recordContacts(ctx, tx, item.message, item.role); err != nil {
				return err
			}
			after = item.rowID
		}
		if len(items) < 256 {
			return nil
		}
	}
}
