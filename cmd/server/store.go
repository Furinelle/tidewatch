package main

import (
	"database/sql"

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
