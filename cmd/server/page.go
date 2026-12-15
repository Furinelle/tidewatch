package main

import (
	"html/template"
	"log"
	"net/http"
	"time"

	"github.com/Furinelle/tidewatch/internal/model"
)

// offlineAfter 是离线判定时间：超过这么久没收到上报就算离线。
const offlineAfter = 30 * time.Second

// row 是状态页表格里的一行。
type row struct {
	Rep    model.Report
	Ago    time.Duration
	Online bool
}

var page = template.Must(template.New("page").Parse(pageHTML))

// handlePage 渲染状态页，每台机器一行。
func handlePage(w http.ResponseWriter, r *http.Request) {
	rows := make(map[string]row)
	mu.Lock()
	for name, rep := range latest {
		ago := time.Since(seen[name])
		rows[name] = row{Rep: rep, Ago: ago.Round(time.Second), Online: ago < offlineAfter}
	}
	mu.Unlock()
	w.Header().Set("Content-Type", "text/html;charset=utf-8")
	if err := page.Execute(w, rows); err != nil {
		log.Println("渲染状态页失败：", err)
	}
}

const pageHTML = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta http-equiv="refresh" content="5">
<title>tidewatch</title>
<style>
body { font-family: sans-serif; margin: 2em; }
table { border-collapse: collapse; }
th, td { border: 1px solid #ccc; padding: 4px 12px; text-align: right; }
.offline { color: #999; background: #f4f4f4; }
a { color: inherit; }
</style>
</head>
<body>
<h1>tidewatch</h1>
<table>
<tr><th>主机</th><th>状态</th><th>CPU</th><th>内存</th><th>磁盘</th><th>负载</th><th>电信</th><th>联通</th><th>移动</th><th>最后上报</th></tr>
{{range .}}
<tr{{if not .Online}} class="offline"{{end}}>
<td><a href="/history?host={{.Rep.Hostname}}">{{.Rep.Hostname}}</a></td>
<td>{{if .Online}}在线{{else}}离线{{end}}</td>
<td>{{printf "%.1f" .Rep.CPU}}%</td>
<td>{{printf "%.1f" .Rep.Mem}}%</td>
<td>{{printf "%.1f" .Rep.Disk}}%</td>
<td>{{printf "%.2f" .Rep.Load1}}</td>
<td>{{with index .Rep.Latency "ct"}}{{printf "%.1f" .}} ms{{else}}—{{end}}</td>
<td>{{with index .Rep.Latency "cu"}}{{printf "%.1f" .}} ms{{else}}—{{end}}</td>
<td>{{with index .Rep.Latency "cm"}}{{printf "%.1f" .}} ms{{else}}—{{end}}</td>
<td>{{.Ago}} 前</td>
</tr>
{{else}}
<tr><td colspan="10">还没有机器上报</td></tr>
{{end}}
</table>
</body>
</html>
`
