package events

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func receive(t *testing.T, s *Stream, count int) []Entry {
	t.Helper()
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	var out []Entry
	for len(out) < count {
		batch, wait := s.Read()
		out = append(out, batch...)
		if len(out) >= count {
			break
		}
		select {
		case <-wait:
		case <-timer.C:
			t.Fatal("等待事件超时")
		}
	}
	return out
}

func TestReplayAndReset(t *testing.T) {
	b := newBus(3, time.Second, 500*time.Millisecond)
	defer b.Close()
	first, err := b.Open("first", Cursor{})
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		b.emit("message.new", "", i)
	}
	batch := receive(t, first, 3)
	for i, entry := range batch {
		if string(entry.Data) != fmt.Sprint(i+1) || i > 0 && entry.ID != batch[i-1].ID+1 {
			t.Fatal("事件 ID 或顺序错误")
		}
	}
	replay, _ := b.Open("replay", Cursor{ID: batch[0].ID, Provided: true})
	if got := receive(t, replay, 2); got[0].ID != batch[1].ID || got[1].ID != batch[2].ID {
		t.Fatal("重放没有从指定 ID 后开始")
	}
	for i := 4; i <= 7; i++ {
		b.emit("message.new", "", i)
	}
	stale, _ := b.Open("stale", Cursor{ID: batch[0].ID, Provided: true})
	reset := receive(t, stale, 1)
	if reset[0].Name != "reset" {
		t.Fatal("历史已淘汰却没有 reset")
	}
	b.emit("message.deleted", "", map[string]string{"id": "mail"})
	if got := receive(t, stale, 1); got[0].Name != "message.deleted" || got[0].ID != reset[0].ID+1 {
		t.Fatal("reset 后未继续接收新事件")
	}
	future, _ := b.Open("future", Cursor{ID: reset[0].ID + 100, Provided: true})
	if got := receive(t, future, 1); got[0].Name != "reset" {
		t.Fatal("未来 ID 没有 reset")
	}
}

func TestFolderMergeAndProgressThrottle(t *testing.T) {
	b := newBus(50, 45*time.Millisecond, 35*time.Millisecond)
	defer b.Close()
	s, _ := b.Open("token", Cursor{})
	b.emit("folder.updated", "folder:a", 1)
	b.emit("folder.updated", "folder:a", 2)
	b.emit("folder.updated", "folder:b", 7)
	b.emit("sync.progress", "", 1)
	b.emit("sync.progress", "", 2)
	b.emit("sync.progress", "", 3)
	first, _ := s.Read()
	if len(first) != 1 || first[0].Name != "sync.progress" || string(first[0].Data) != "1" {
		t.Fatal("进度没有立即首发或文件夹没有合并")
	}
	batch := receive(t, s, 3)
	if len(batch) != 3 {
		t.Fatalf("重复发送：%v", batch)
	}
	got := make(map[string][]int)
	for _, entry := range batch {
		var n int
		if err := json.Unmarshal(entry.Data, &n); err != nil {
			t.Fatal(err)
		}
		got[entry.Name] = append(got[entry.Name], n)
	}
	if fmt.Sprint(got["sync.progress"]) != "[3]" || len(got["folder.updated"]) != 2 || !(got["folder.updated"][0] == 2 || got["folder.updated"][1] == 2) || !(got["folder.updated"][0] == 7 || got["folder.updated"][1] == 7) {
		t.Fatalf("合并数据不符：%v", got)
	}
}

func TestPerSessionConnectionEviction(t *testing.T) {
	b := New()
	defer b.Close()
	var all []*Stream
	for i := 0; i < 6; i++ {
		s, _ := b.Open("one", Cursor{})
		all = append(all, s)
	}
	other, _ := b.Open("other", Cursor{})
	closed := func(s *Stream) bool {
		select {
		case <-s.Done():
			return true
		default:
			return false
		}
	}
	if !closed(all[0]) {
		t.Fatal("第六条没有替换最早连接")
	}
	for _, s := range all[1:] {
		if closed(s) {
			t.Fatal("误关其它连接")
		}
	}
	b.CloseSession("one")
	for _, s := range all {
		if !closed(s) {
			t.Fatal("退出后仍有连接")
		}
	}
	if closed(other) {
		t.Fatal("关闭了另一会话")
	}
	b.Close()
	if !closed(other) {
		t.Fatal("关机未清除连接")
	}
}
