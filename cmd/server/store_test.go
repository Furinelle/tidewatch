package main

import (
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
