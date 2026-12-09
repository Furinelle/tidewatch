package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/Furinelle/tidewatch/internal/model"
)

// token 是 agent 上报时要带的口令，main 里从环境变量读进来，handler 里用来核对。
var token string

// latest 保存每台机器最近一次的上报，键是主机名。
var latest = make(map[string]model.Report)

// seen 记录 server 收到每台机器上报的时间，用来判定离线。
var seen = make(map[string]time.Time)

// mu 保护 latest，读和写都要先拿锁。
var mu sync.Mutex

// handleReport 处理 agent 的上报：核对 token，解码 JSON，存进 latest。
func handleReport(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+token {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var rep model.Report
	if err := json.NewDecoder(r.Body).Decode(&rep); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	mu.Lock()
	latest[rep.Hostname] = rep
	seen[rep.Hostname] = time.Now()
	mu.Unlock()
}

// handleStatus 返回所有机器的最新状态。
func handleStatus(w http.ResponseWriter, r *http.Request) {
	mu.Lock()
	defer mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(latest)
}

func main() {
	token = os.Getenv("MONITOR_TOKEN")
	if token == "" {
		log.Fatal("没有设置 MONITOR_TOKEN")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /report", handleReport)
	mux.HandleFunc("GET /api/status", handleStatus)
	mux.HandleFunc("GET /{$}", handlePage)
	notify := func(msg string) { log.Println("告警：", msg) }
	bot, chat := os.Getenv("TG_BOT_TOKEN"), os.Getenv("TG_CHAT_ID")
	if bot != "" && chat != "" {
		client := &http.Client{Timeout: 10 * time.Second}
		notify = func(msg string) {
			err := sendTelegram(client, bot, chat, msg)
			if err != nil {
				log.Println(err)
			}
		}
	}
	go alertLoop(context.Background(), 10*time.Second, notify)
	log.Println("tidewatch server listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}
