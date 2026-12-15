package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Furinelle/tidewatch/internal/model"
)

// getHistory 用 query（不带问号的查询字符串）调一次 handleHistory，返回记录下来的响应。
func getHistory(t *testing.T, query string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest("GET", "/api/history?"+query, nil)
	w := httptest.NewRecorder()
	handleHistory(w, req)
	return w
}

func TestHistory(t *testing.T) {
	tests := []struct {
		name     string
		query    string
		wantCode int
		wantLen  int
	}{
		{"没带 host", "from=0&to=9999999999", http.StatusBadRequest, 0},
		{"全部", "host=web-1&from=0&to=9999999999", http.StatusOK, 3},
		{"from 不是数字", "host=web-1&from=abc&to=9999999999", http.StatusBadRequest, 0},
		{"只要中间一条", "host=web-1&from=1800000060&to=1800000060", http.StatusOK, 1},
		{"没有的机器", "host=nope&from=0&to=9999999999", http.StatusOK, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setup(t)
			base := time.Unix(1_800_000_000, 0)
			for i := range 3 {
				err := saveReport(model.Report{Hostname: "web-1", CPU: float64(i)}, base.Add(time.Duration(i)*time.Minute))
				if err != nil {
					t.Fatal(err)
				}
			}
			w := getHistory(t, tt.query)
			if w.Code != tt.wantCode {
				t.Fatalf("状态码 = %d，想要 %d", w.Code, tt.wantCode)
			}
			if w.Code != http.StatusOK {
				return
			}
			var got []point
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if len(got) != tt.wantLen {
				t.Errorf("点数 = %d，想要 %d", len(got), tt.wantLen)
			}
		})
	}
}
