package sqlite

import (
	"context"
	"time"

	"smail/internal/store"
)

const pendingBodiesSQL = `WITH newest AS (
 SELECT rowid FROM messages WHERE folder_id=? AND folder_role='inbox' AND received_at>=?
 ORDER BY received_at DESC,id DESC LIMIT 50
) SELECT json_remove(m.data,'$.Text','$.HTML'),m.folder_role,m.snippet_ready,m.otp_code,m.otp_expires_at,m.otp_confidence,m.received_at
 FROM newest n JOIN messages m ON m.rowid=n.rowid
 WHERE m.snippet_ready=1 AND coalesce(json_extract(m.data,'$.BodyFetched'),0)=0 AND json_extract(m.data,'$.Size')<=2097152
 ORDER BY m.received_at DESC,m.id DESC`

func (d *DB) PendingBodies(ctx context.Context, id string, cutoff time.Time) ([]store.Message, error) {
	rows, err := d.db.QueryContext(ctx, pendingBodiesSQL, id, cutoff.UnixMicro())
	return collect(rows, err, readMessage)
}
