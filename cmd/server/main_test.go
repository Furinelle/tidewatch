package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Furinelle/tidewatch/internal/model"
)

// setup 把 server 的全局状态重置成干净的，并设好测试用的 token。
func setup(t *testing.T) {
	t.Helper()
	token = "test-token"
	mu.Lock()
	latest = make(map[string]model.Report)
	seen = make(map[string]time.Time)
	down = make(map[string]bool)
	mu.Unlock()
	d, err := openDB(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	db = d
}

// countRows 返回 reports 表里 host 这台机器有几行。
func countRows(t *testing.T, host string) int {
	t.Helper()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM reports WHERE host = ?", host).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// postReport 带上 auth（Authorization 头，空字符串表示不带）和 body，调一次 handleReport，返回记录下来的响应。
func postReport(t *testing.T, auth, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest("POST", "/report", strings.NewReader(body))
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	w := httptest.NewRecorder()
	handleReport(w, req)
	return w
}

func TestReport(t *testing.T) {
	tests := []struct {
		name      string
		auth      string
		body      string
		wantCode  int
		wantSaved bool
	}{
		{"没带 token", "", "", http.StatusUnauthorized, false},
		{"token 错", "Bearer wrong", "", http.StatusUnauthorized, false},
		{"token 对、JSON 坏了", "Bearer test-token", `{"hostname":`, http.StatusBadRequest, false},
		{"token 对、JSON 正常", "Bearer test-token", `{"hostname":"web-1","cpu":12.5}`, http.StatusOK, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setup(t)
			w := postReport(t, tt.auth, tt.body)
			if w.Code != tt.wantCode {
				t.Errorf("状态码 = %d，想要 %d", w.Code, tt.wantCode)
			}
			_, ok := latest["web-1"]
			if ok != tt.wantSaved {
				t.Errorf("存进 latest = %v，想要 %v", ok, tt.wantSaved)
			}
			got := countRows(t, "web-1") == 1
			if got != tt.wantSaved {
				t.Errorf("写进数据库 = %v，想要 %v", got, tt.wantSaved)
			}
		})
	}
}

func TestCheckAlerts(t *testing.T) {
	setup(t)
	now := time.Now()
	steps := []struct {
		ago  time.Duration
		want int
	}{
		{10 * time.Second, 0},
		{offlineAfter + 10*time.Second, 0},
		{5 * time.Second, 0},
		{offlineAfter + alertGrace + 10*time.Second, 1},
		{offlineAfter + alertGrace + 20*time.Second, 0},
		{5 * time.Second, 1},
		{5 * time.Second, 0},
	}
	for i, s := range steps {
		seen["web-1"] = now.Add(-s.ago)
		msgs := checkAlerts(now)
		if len(msgs) != s.want {
			t.Errorf("第 %d 步（%v 前上报）：返回 %d 条 %v，想要 %d 条", i+1, s.ago, len(msgs), msgs, s.want)
		}
	}
}

func TestAlertLoopStops(t *testing.T) {
	setup(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		alertLoop(ctx, time.Millisecond, func(string) {})
		close(done)
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cancel 以后 alertLoop 1 秒内没有退出")
	}
}

func TestStatus(t *testing.T) {
	tests := []struct {
		name  string
		hosts []string
	}{
		{"没有机器", nil},
		{"一台机器", []string{"web-1"}},
		{"两台机器", []string{"web-1", "db-1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setup(t)
			for _, h := range tt.hosts {
				latest[h] = model.Report{Hostname: h}
			}
			req := httptest.NewRequest("GET", "/api/status", nil)
			w := httptest.NewRecorder()
			handleStatus(w, req)
			if w.Code != http.StatusOK {
				t.Errorf("状态码 = %d，想要 %d", w.Code, http.StatusOK)
			}
			ct := w.Result().Header.Get("Content-Type")
			if ct != "application/json" {
				t.Errorf("Content-Type = %q，想要 %q", ct, "application/json")
			}
			var got map[string]model.Report
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatalf("响应不是合法的 JSON：%v", err)
			}
			if len(got) != len(tt.hosts) {
				t.Errorf("返回了 %d 台机器，想要 %d 台", len(got), len(tt.hosts))
			}
			for _, h := range tt.hosts {
				if _, ok := got[h]; !ok {
					t.Errorf("响应里没有 %s", h)
				}
			}
		})
	}
}
