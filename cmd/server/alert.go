package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// down 记录已经发过离线告警的机器，和 latest、seen 一样由 mu 保护。
var down = make(map[string]bool)

// alertGrace 是告警宽限期：判定离线以后再等这么久还没恢复，才发离线告警。
const alertGrace = 180 * time.Second

// checkAlerts 找出状态刚发生变化的机器，返回要发的告警文字。
func checkAlerts(now time.Time) []string {
	var msgs []string
	mu.Lock()
	defer mu.Unlock()
	for name, t := range seen {
		offline := now.Sub(t) >= offlineAfter+alertGrace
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

// sendTelegram 通过 Telegram Bot API 给 chatID 发一条文字消息。
func sendTelegram(client *http.Client, botToken, chatID, text string) error {
	resp, err := client.PostForm("https://api.telegram.org/bot"+botToken+"/sendMessage",
		url.Values{"chat_id": {chatID}, "text": {text}})
	if err != nil {
		// 报错里带着完整 URL，URL 里有 bot token，只留下原因，免得 token 进日志
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("发送 Telegram 失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Telegram 返回 %s", resp.Status)
	}
	return nil
}
