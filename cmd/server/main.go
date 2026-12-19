package main

import (
	"context"
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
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
	now := time.Now()
	mu.Lock()
	latest[rep.Hostname] = rep
	seen[rep.Hostname] = now
	mu.Unlock()
	if err := saveReport(rep, now); err != nil {
		log.Println("写数据库失败：", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}

// handleStatus 返回所有机器的最新状态。
func handleStatus(w http.ResponseWriter, r *http.Request) {
	mu.Lock()
	defer mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(latest)
}

func main() {
	addr := flag.String("addr", ":8080", "监听地址")
	dbPath := flag.String("db", "tidewatch.db", "SQLite 数据库文件")
	pprofOn := flag.Bool("pprof", false, "在 127.0.0.1:6060 打开 pprof，只在本机压测时用")
	flag.Parse()
	token = os.Getenv("MONITOR_TOKEN")
	if token == "" {
		log.Fatal("没有设置 MONITOR_TOKEN")
	}
	var err error
	db, err = openDB(*dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := loadLatest(); err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /report", handleReport)
	mux.HandleFunc("GET /api/status", handleStatus)
	mux.HandleFunc("GET /{$}", handlePage)
	mux.HandleFunc("GET /api/history", handleHistory)
	mux.HandleFunc("GET /history", handleHistoryPage)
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
	if *pprofOn {
		go servePprof()
	}
	go alertLoop(ctx, 10*time.Second, notify)
	go cleanupLoop(ctx, time.Hour, keepFor)
	srv := &http.Server{Addr: *addr, Handler: mux}
	go func() {
		if err := srv.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	log.Println("tidewatch server listening on", *addr)
	<-ctx.Done()
	srv.Shutdown(context.Background())
	log.Println("server 已退出")
}
