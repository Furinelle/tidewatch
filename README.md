# tidewatch

用 Go 写的轻量服务器监控面板。每台机器上跑一个 agent，每 5 秒采集一次本机状态和到国内三网的延迟，上报给 server；server 在网页上用表格列出所有机器，超过 30 秒没收到上报的标为离线。

这是我学 Go 时从零手写的项目，还在开发中。

![状态页：两台在线，一台离线](docs/screenshot.png)

## 架构

```text
agent -name web-1 ──┐
agent -name web-2 ──┼── POST /report ──> server :8080 ──┬── GET /           ──> 状态页（浏览器）
agent -name db-1  ──┘                                   └── GET /api/status ──> JSON
```

- **agent**：采集 CPU、内存、磁盘、负载、开机时长和三网延迟，每 5 秒用 JSON 上报一次，请求头带 `Authorization: Bearer <token>`。
- **server**：核对 token，把每台机器最近一次的上报和收到的时间存在内存里（`map` + `sync.Mutex`）。
- **状态页**：`html/template` 渲染的表格，每 5 秒自动刷新。

## 功能

- 采集：CPU 使用率（采样 1 秒）、内存使用率、根分区 `/` 使用率、1 分钟负载、开机时长。
- 三网延迟：到电信、联通、移动测速点的 TCP 连接耗时，三个同时测，每个最多等 2 秒；测不通的那一项不上报，页面上显示「——」。
- 离线判定：server 超过 30 秒没收到某台机器的上报，就把它标为离线（整行变灰）。
- 一台电脑可以用不同的 `-name` 起多个 agent，模拟多台机器。

## 运行

需要 Go 1.27.4 或更高版本。

```bash
go build -o bin/ ./cmd/...
```

编出 `bin/server` 和 `bin/agent` 两个可执行文件。server 和 agent 都从环境变量 `MONITOR_TOKEN` 读 token，两边必须一样，没设置就直接退出。

```bash
# 终端 1：server，监听 :8080（端口暂时写死在代码里）
MONITOR_TOKEN=change-me ./bin/server

# 终端 2：agent
MONITOR_TOKEN=change-me ./bin/agent -name web-1 -server http://localhost:8080
```

然后用浏览器打开 <http://localhost:8080/>。

agent 的参数：

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-name` | 本机主机名 | 上报用的主机名 |
| `-server` | `http://localhost:8080` | server 地址 |

### 本机演示

```bash
export MONITOR_TOKEN=change-me
./bin/server &
./bin/agent -name web-1 > /tmp/web-1.log 2>&1 &
./bin/agent -name web-2 > /tmp/web-2.log 2>&1 &
./bin/agent -name db-1 > /tmp/db-1.log 2>&1 &
kill %3   # 停掉 web-2，30 秒后状态页上它变成离线
```

在 macOS（arm64）上测得：agent 二进制 9.5 MB、server 12 MB；运行时 agent 约占 14 MB 内存（RSS），server 约 15 MB。

## 接口

| 方法和路径 | 说明 |
| --- | --- |
| `POST /report` | agent 上报。token 不对回 401，JSON 解不开回 400，成功回 200 |
| `GET /api/status` | 所有机器最近一次的上报，JSON 对象，键是主机名 |
| `GET /` | 状态页 |

上报的 JSON：

```json
{
  "hostname": "web-1",
  "cpu": 13.2,
  "mem": 68.4,
  "disk": 2.5,
  "load1": 1.55,
  "uptime": 539503,
  "timestamp": 1796635102,
  "latency": { "ct": 5.9, "cu": 8.9, "cm": 6.6 }
}
```

`cpu`、`mem`、`disk` 是百分比，`uptime` 是秒，`timestamp` 是 Unix 秒，`latency` 是毫秒。

## 实现要点

- **用 gopsutil 采集**：跨平台，在 macOS 上也能开发和演示。在 Linux 上它读的是 `/proc`，比如内存使用率是 `(MemTotal − MemAvailable) / MemTotal`。
- **三网延迟并发测量**：每个测速点一个 goroutine，用 `net.DialTimeout` 测 TCP 连接耗时，`sync.WaitGroup` 等三个都结束，结果写进同一个 map 时用 `sync.Mutex` 加锁。三个同时测，最慢 2 秒就能拿到结果；一个接一个测的话最多要 6 秒。
- **上报和鉴权**：`http.Client` 设了 5 秒超时，server 卡住时 agent 不会一直等下去；上报失败只记日志，下一轮再试，不退出。server 核对 `Authorization: Bearer` 请求头，token 不对回 401，JSON 解不开回 400。token 从环境变量读，不写进代码和仓库。
- **并发安全**：`net/http` 每个请求都在单独的 goroutine 里处理，多个 agent 的上报和页面请求会同时读写同一个 map，所以读写都要先拿 `sync.Mutex`。我先故意不加锁，发现两个 agent 错开上报时 `go run -race` 测不出问题，改用 50 个并发 curl 同时请求才让 `-race` 报出数据竞争；加锁之后同样的测试不再报。
- **离线判定**：按 server 自己收到上报的时间（`time.Since`）判断，不用 agent 上报的 `timestamp`，这样 agent 机器的时钟不准也不会误判。
- **状态页**：用 `html/template` 渲染，主机名这类 agent 发来的字段会自动转义，`-name '<script>…'` 只会显示成文字，不会被浏览器执行。模板遍历 map 时按键排序，每次刷新行的顺序都不变。拿锁复制完数据就解锁，再往浏览器写页面，减少占锁的时间。
- **路由**：用 Go 1.22 起支持的带方法的路由，如 `POST /report`，方法不对自动回 405；`GET /{$}` 只匹配根路径，别的路径照常回 404。

## 目录结构

```text
cmd/agent/main.go         agent：采集、测延迟、定时上报
cmd/server/main.go        server：接收上报、/api/status
cmd/server/page.go        server：状态页和离线判定
internal/model/report.go  agent 和 server 共用的上报结构 Report
```

## 计划中

- 交叉编译 Linux 版 agent，部署到 VPS，用 systemd 管理。
- 用 `httptest` 给 `/report` 写表驱动测试。
- agent 收到 Ctrl+C 或 `SIGTERM` 时优雅退出。
- 离线时发 Telegram 告警。
- 保存历史数据，画趋势图。
- Linux 版 agent 改成自己解析 `/proc`。
- server 端口改成可配置。
