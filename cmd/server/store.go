package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"time"

	"github.com/Furinelle/tidewatch/internal/model"
	_ "modernc.org/sqlite"
)

// db 是保存历史数据的 SQLite 数据库，main 里打开，和 latest 一样是全局变量。
var db *sql.DB

// openDB 打开 path 处的 SQLite 数据库，reports 表和索引不存在就建好。
func openDB(path string) (*sql.DB, error) {
	d, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	d.SetMaxOpenConns(1)
	_, err = d.Exec(`CREATE TABLE IF NOT EXISTS reports (
	host TEXT NOT NULL,
	ts INTEGER NOT NULL,
	cpu REAL,
	mem REAL,
	disk REAL,
	load1 REAL,
	latency TEXT
);
CREATE INDEX IF NOT EXISTS reports_host_ts ON reports (host,ts);`)
	if err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

// saveReport 把一条上报写进 reports 表，t 是 server 收到它的时间。
func saveReport(rep model.Report, t time.Time) error {
	lat, err := json.Marshal(rep.Latency)
	if err != nil {
		return err
	}
	_, err = db.Exec("INSERT INTO reports (host,ts,cpu,mem,disk,load1,latency) VALUES (?,?,?,?,?,?,?)", rep.Hostname, t.Unix(), rep.CPU, rep.Mem, rep.Disk, rep.Load1, string(lat))
	return err
}

// loadLatest 从数据库取出每台机器最近一次的上报，放回 latest 和 seen，server 启动时调用。
func loadLatest() error {
	rows, err := db.Query("SELECT DISTINCT host FROM reports")
	if err != nil {
		return err
	}
	defer rows.Close()
	var hosts []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			return err
		}
		hosts = append(hosts, h)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, h := range hosts {
		var rep model.Report
		var ts int64
		var lat string
		if err := db.QueryRow("SELECT host, ts, cpu, mem, disk, load1, latency FROM reports WHERE host = ? ORDER BY ts DESC LIMIT 1", h).Scan(&rep.Hostname, &ts, &rep.CPU, &rep.Mem, &rep.Disk, &rep.Load1, &lat); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(lat), &rep.Latency); err != nil {
			return err
		}
		mu.Lock()
		latest[h] = rep
		seen[h] = time.Unix(ts, 0)
		mu.Unlock()
	}
	return nil
}

// keepFor 是历史数据保留多久，更早的由 cleanupLoop 删掉。
const keepFor = 7 * 24 * time.Hour

// deleteBefore 删掉 t 以前的上报，返回删了多少行。
func deleteBefore(t time.Time) (int64, error) {
	res, err := db.Exec("DELETE FROM reports WHERE ts < ?", t.Unix())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// cleanupLoop 每隔 every 删一次超过 keep 的旧数据；ctx 结束时返回。
func cleanupLoop(ctx context.Context, every, keep time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			n, err := deleteBefore(now.Add(-keep))
			if err != nil {
				log.Println("清理旧数据失败：", err)
			}
			if n > 0 {
				log.Printf("清理了 %d 条旧数据", n)
			}
		}
	}
}
