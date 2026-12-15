package main

import (
	_ "embed"
	"net/http"
)

// historyHTML 是趋势图页面，编译时从 history.html 读进来。页面里的 JS 再去调 /api/history 取数据。
//
//go:embed history.html
var historyHTML string

// handleHistoryPage 返回趋势图页面，看哪台机器由地址里的 ?host= 决定。
func handleHistoryPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html;charset=utf-8")
	w.Write([]byte(historyHTML))
}
