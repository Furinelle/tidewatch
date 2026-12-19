package main

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestPercentile(t *testing.T) {
	var sorted []time.Duration
	for i := range 101 {
		sorted = append(sorted, time.Duration(i))
	}
	for _, p := range []int{0, 50, 99, 100} {
		if got := percentile(sorted, p); got != time.Duration(p) {
			t.Errorf("percentile(0..100, %d) = %d，想要 %d", p, got, p)
		}
	}
	if got := percentile([]time.Duration{7}, 99); got != 7 {
		t.Errorf("只有一个数时 P99 = %d，想要 7", got)
	}
}

func TestRunAgent(t *testing.T) {
	tests := []struct {
		name  string
		code  int
		every time.Duration
		min   int
		max   int
	}{
		{"不等间隔", http.StatusOK, 0, 10, 1 << 30},
		{"每 50 毫秒一次", http.StatusOK, 50 * time.Millisecond, 3, 5},
		{"server 回 500", http.StatusInternalServerError, 50 * time.Millisecond, 3, 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var served atomic.Int64
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				served.Add(1)
				time.Sleep(time.Millisecond)
				w.WriteHeader(tt.code)
			}))
			defer srv.Close()
			rs := runAgent(newClient(1), srv.URL, "test-token", "sim-0000", tt.every, time.Now().Add(200*time.Millisecond))
			if int64(len(rs)) != served.Load() {
				t.Errorf("返回 %d 条结果，server 收到 %d 个请求", len(rs), served.Load())
			}
			if len(rs) < tt.min || len(rs) > tt.max {
				t.Errorf("200 毫秒里发了 %d 次，想要 %d 到 %d 次", len(rs), tt.min, tt.max)
			}
			for _, r := range rs {
				if (r.err == nil) != (tt.code == http.StatusOK) {
					t.Fatalf("server 回 %d 时 err = %v", tt.code, r.err)
				}
				if r.took < time.Millisecond {
					t.Fatalf("耗时 %v，比 server 处理的 1 毫秒还短", r.took)
				}
			}
		})
	}
}
