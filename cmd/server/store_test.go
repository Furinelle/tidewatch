package main

import (
	"context"
	"testing"
	"time"

	"github.com/Furinelle/tidewatch/internal/model"
)

func TestLoadLatest(t *testing.T) {
	setup(t)
	base := time.Unix(1_800_000_000, 0)
	saves := []struct {
		rep model.Report
		at  time.Time
	}{
		{model.Report{Hostname: "web-1", CPU: 10}, base},
		{model.Report{Hostname: "web-1", CPU: 20}, base.Add(time.Minute)},
		{model.Report{Hostname: "db-1", CPU: 30}, base},
	}
	for _, s := range saves {
		if err := saveReport(s.rep, s.at); err != nil {
			t.Fatal(err)
		}
	}
	if err := loadLatest(); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		host    string
		wantCPU float64
		wantAt  time.Time
	}{
		{"db-1", 30, base},
		{"web-1", 20, base.Add(time.Minute)},
	}
	if len(latest) != len(tests) {
		t.Errorf("恢复了 %d 台，想要 %d 台", len(latest), len(tests))
	}
	for _, tt := range tests {
		if got := latest[tt.host].CPU; got != tt.wantCPU {
			t.Errorf("%s 的 CPU = %v，想要 %v", tt.host, got, tt.wantCPU)
		}
		if got := seen[tt.host]; !got.Equal(tt.wantAt) {
			t.Errorf("%s 的上报时间 = %v，想要 %v", tt.host, got, tt.wantAt)
		}
	}
}

func TestDeleteBefore(t *testing.T) {
	setup(t)
	now := time.Now()
	ages := []time.Duration{
		8 * 24 * time.Hour,
		keepFor,
		6 * 24 * time.Hour,
	}
	const wantDeleted, wantLeft = 1, 2
	for _, age := range ages {
		if err := saveReport(model.Report{Hostname: "web-1"}, now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	n, err := deleteBefore(now.Add(-keepFor))
	if err != nil {
		t.Fatal(err)
	}
	if n != wantDeleted {
		t.Errorf("删了 %d 行，想要 %d 行", n, wantDeleted)
	}
	if got := countRows(t, "web-1"); got != wantLeft {
		t.Errorf("剩下 %d 行，想要 %d 行", got, wantLeft)
	}
}

func TestCleanupLoopStops(t *testing.T) {
	setup(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		cleanupLoop(ctx, time.Millisecond, keepFor)
		close(done)
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cancel 以后 cleanupLoop 1 秒内没有退出")
	}
}
