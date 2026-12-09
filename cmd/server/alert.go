package main

import (
	"context"
	"time"
)

// down 记录已经发过离线告警的机器，和 latest、seen 一样由 mu 保护。
var down = make(map[string]bool)

// checkAlerts 找出状态刚发生变化的机器，返回要发的告警文字。
func checkAlerts(now time.Time) []string {
	var msgs []string
	mu.Lock()
	defer mu.Unlock()
	for name, t := range seen {
		offline := now.Sub(t) >= offlineAfter
		if offline && !down[name] {
			msgs = append(msgs, name+" 离线")
			down[name] = true
		} else if !offline && down[name] {
			msgs = append(msgs, name+" 恢复在线")
			down[name] = false
		}
	}
	return msgs
}

// alertLoop 每隔 every 检查一次，有告警就交给 notify；ctx 结束时返回。
func alertLoop(ctx context.Context, every time.Duration, notify func(string)) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			for _, c := range checkAlerts(now) {
				notify(c)
			}
		}
	}
}
