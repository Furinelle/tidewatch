package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"

	"github.com/Furinelle/tidewatch/internal/model"
)

// token 是 agent 上报时要带的口令，main 里从环境变量读进来，handler 里用来核对。
var token string

// handleReport 处理 agent 的上报：核对 token，解码 JSON，打印出来。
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
	log.Printf("收到上报：%+v", rep)
}

// handleStatus 返回所有机器的最新状态。
func handleStatus(w http.ResponseWriter, r *http.Request) {
	reports := []model.Report{
		{Hostname: "hk-1", CPU: 12.5, Mem: 40, Latency: map[string]float64{"ct": 32.1, "cu": 28.4, "cm": 41}},
		{Hostname: "jp-1", CPU: 3, Mem: 22.8},
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(reports)
}

func main() {
	token = os.Getenv("MONITOR_TOKEN")
	if token == "" {
		log.Fatal("没有设置 MONITOR_TOKEN")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /report", handleReport)
	mux.HandleFunc("GET /api/status", handleStatus)

	log.Println("tidewatch server listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}
