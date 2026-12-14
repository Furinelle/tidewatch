package main

import (
	"database/sql"
	"encoding/json"
	"time"

	"github.com/Furinelle/tidewatch/internal/model"
	_ "modernc.org/sqlite"
)

// db 是保存历史数据的 SQLite 数据库，main 里打开，和 latest 一样是全局变量。
var db *sql.DB

// openDB 打开 path 处的 SQLite 数据库，reports 表和索引不存在就建好。
func openDB(path string) (*sql.DB, error) {
	d, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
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
