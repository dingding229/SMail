package sqlite

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"smail/internal/store"
)

func TestMessageQueryPlans(t *testing.T) {
	d := openTestDB(t, filepath.Join(t.TempDir(), "plans.db"))
	ctx := context.Background()
	flag := true
	for _, tc := range []struct {
		name   string
		filter store.MessageFilter
		fts    string
		short  []string
		index  string
	}{
		{"folder", store.MessageFilter{FolderID: "f"}, "", nil, "messages_folder_date"},
		{"deep", store.MessageFilter{FolderID: "f", Cursor: "eyJkIjoxLCJpIjoibSIsInciOjF9"}, "", nil, "messages_folder_date"},
		{"account", store.MessageFilter{AccountID: "a"}, "", nil, "messages_account_date"},
		{"unified role", store.MessageFilter{OnlyEnabled: true, Role: store.RoleInbox}, "", nil, "messages_role_date"},
		{"unified all", store.MessageFilter{OnlyEnabled: true}, "", nil, "messages_date"},
		{"starred", store.MessageFilter{OnlyEnabled: true, AllStarred: true}, "", nil, "messages_starred_date"},
		{"unread", store.MessageFilter{FolderID: "f", Unread: &flag}, "", nil, "messages_folder_seen"},
		{"attachment", store.MessageFilter{FolderID: "f", HasAttachments: &flag}, "", nil, "messages_folder_date"},
		{"short search", store.MessageFilter{OnlyEnabled: true, Role: store.RoleInbox}, "", []string{"中文"}, "messages_role_date"},
		{"FTS", store.MessageFilter{OnlyEnabled: true, Role: store.RoleInbox}, `"中文主题"`, nil, "VIRTUAL TABLE INDEX"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := tc.filter
			f.SummaryOnly, f.Limit = true, 50
			query, args, _, err := d.messagePageSQL(ctx, f, tc.fts, tc.short)
			requireOK(t, err)
			checkQueryPlan(t, d, tc.index, query, args...)
		})
	}
	checkQueryPlan(t, d, "COVERING INDEX messages_folder_seen", folderCountsSQL, "f")
	checkQueryPlan(t, d, "messages_account_thread_date", threadMessagesSQL, "a", "thread", "m")
}

func checkQueryPlan(t *testing.T, d *DB, want, query string, args ...any) {
	t.Helper()
	rows, err := d.db.QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+query, args...)
	requireOK(t, err)
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var id, parent, aux int
		var text string
		requireOK(t, rows.Scan(&id, &parent, &aux, &text))
		lines = append(lines, text)
	}
	requireOK(t, rows.Err())
	plan := strings.Join(lines, " | ")
	t.Log(plan)
	if !strings.Contains(plan, want) {
		t.Errorf("查询计划未使用 %s", want)
	}
}
