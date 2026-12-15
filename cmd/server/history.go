package main

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
)

// point 是趋势图上的一个点。
type point struct {
	TS      int64              `json:"ts"`
	CPU     float64            `json:"cpu"`
	Mem     float64            `json:"mem"`
	Disk    float64            `json:"disk"`
	Load1   float64            `json:"load1"`
	Latency map[string]float64 `json:"latency"`
}

// maxPoints 是一次最多返回多少个点，多了就隔几行取一行。
const maxPoints = 300

// handleHistory 返回一台机器在 from 到 to（Unix 秒，两头都算）之间的上报，按时间从早到晚排。
func handleHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	host := q.Get("host")
	from, err1 := strconv.ParseInt(q.Get("from"), 10, 64)
	to, err2 := strconv.ParseInt(q.Get("to"), 10, 64)
	if host == "" || err1 != nil || err2 != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	rows, err := db.Query("SELECT ts, cpu, mem, disk, load1, latency FROM reports WHERE host = ? AND ts BETWEEN ? AND ? ORDER BY ts", host, from, to)
	if err != nil {
		log.Println("查询历史失败：", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	pts := []point{}
	for rows.Next() {
		var p point
		var lat string
		if err := rows.Scan(&p.TS, &p.CPU, &p.Mem, &p.Disk, &p.Load1, &lat); err != nil {
			log.Println("查询历史失败：", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if err := json.Unmarshal([]byte(lat), &p.Latency); err != nil {
			log.Println("查询历史失败：", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		pts = append(pts, p)
	}
	if err := rows.Err(); err != nil {
		log.Println("查询历史失败：", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	step := len(pts)/maxPoints + 1
	sampled := []point{}
	for i := 0; i < len(pts); i += step {
		sampled = append(sampled, pts[i])
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(sampled)
}
