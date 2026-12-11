package service

import (
	"testing"
	"time"
)

func TestCreateRetries(t *testing.T) {
	var c createRetries
	now := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	if c.get(1, "abc", now) != 0 {
		t.Fatal("chưa có gì mà đã khớp")
	}
	c.put(1, "abc", 42, now)
	c.put(1, "", 43, now) // không có request_id: không nhớ
	if got := c.get(1, "abc", now.Add(time.Minute)); got != 42 {
		t.Fatalf("cùng CTV, cùng request_id: %d", got)
	}
	if c.get(2, "abc", now) != 0 || c.get(1, "khac", now) != 0 || c.get(1, "", now) != 0 {
		t.Fatal("CTV khác / request_id khác / rỗng không được khớp")
	}
	if c.get(1, "abc", now.Add(createRetryTTL+time.Second)) != 0 {
		t.Fatal("quá hạn vẫn khớp")
	}
}
