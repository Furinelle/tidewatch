package main

import (
	"net/http"
	"net/http/httptest"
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
	mu.Unlock()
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
		})
	}
}
