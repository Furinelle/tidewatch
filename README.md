# tidewatch

用 Go 写的轻量服务器监控面板。每台机器上跑一个 agent，每 5 秒采集一次本机状态和到国内三网的延迟，上报给 server；server 在网页上用表格列出所有机器，超过 30 秒没收到上报的标为离线；离线后再过 3 分钟宽限期还没恢复才发告警，恢复时再发一次。每条上报都存进 SQLite，保留 7 天，点主机名能看这台机器的趋势图。

已部署在一台 VPS 上：<https://tide.furina.ai>。

这是我学 Go 时从零开始写的项目，还在开发中。核心逻辑是我自己写的，测试里的辅助函数、Telegram 发送函数、趋势图页面、压测工具里的样板代码和测试、压测脚本、pprof 开关、部署用的 systemd unit 和部署脚本、CI 配置和这份 README 借助了 AI。

![状态页：两台在线，一台离线](docs/screenshot.png)

## 架构

```text
agent -name web-1 ──┐                                   ┌── GET /             ──> 状态页（浏览器）
agent -name web-2 ──┼── POST /report ──> server :8080 ──┼── GET /history      ──> 趋势图（浏览器）
agent -name db-1  ──┘                      │            ├── GET /api/status   ──> JSON
                                           ▼            └── GET /api/history  ──> JSON
                                     SQLite（保留 7 天）
```

- **agent**：采集 CPU、内存、磁盘、负载、开机时长和三网延迟，每 5 秒用 JSON 上报一次，请求头带 `Authorization: Bearer <token>`。
- **server**：核对 token，把每台机器最近一次的上报和收到的时间存在内存里（`map` + `sync.Mutex`），同时每条上报写一行进 SQLite；启动时从库里恢复每台机器最近一次的上报。
- **状态页**：`html/template` 渲染的表格，每 5 秒自动刷新。
- **趋势图**：`/history` 页面从 `/api/history` 取数据，画 CPU、内存、磁盘、负载和三网延迟的折线图。
- **告警**：server 后台每 10 秒检查一次，机器离线超过宽限期、恢复时各告警一次。默认写进 server 日志，配置了 Telegram bot 时发到 Telegram。

## 功能

- 采集：CPU 使用率（采样 1 秒）、内存使用率、根分区 `/` 使用率、1 分钟负载、开机时长。
- 三网延迟：到上海电信、联通、移动测速点的 TCP 连接耗时，三个同时测，每个最多等 2 秒；测不通的那一项不上报，页面上显示「——」。
- 离线判定：server 超过 30 秒没收到某台机器的上报，就把它标为离线（整行变灰）。
- 掉线告警：离线以后再等 3 分钟宽限期（参考 Komari 的默认值），还没恢复才发一次「web-2 离线」，之后不重复；恢复上报后发一次「web-2 恢复在线」。宽限期内就恢复的（比如重启升级 agent），离线和恢复都不发。
- 历史数据：每条上报存一行进 SQLite，保留 7 天，server 每小时删一次更早的数据。一台机器存满 7 天约 17～19 MB（估算）。
- 趋势图：状态页点主机名进入趋势图，可选最近 1 小时、6 小时、24 小时、7 天；数据超过 300 个点时均匀抽样；中间没有上报的时段，线会断开；鼠标悬停显示当时的数值，图下面有数据表。
- 重启恢复：server 启动时从库里读出每台机器最近一次的上报，重启后状态页马上就有数据；重启前就已离线的机器，照样判离线、照样告警。
- 优雅退出：agent 和 server 收到 Ctrl+C 或 `SIGTERM`（`kill`、`systemctl stop`）时，把手上的事做完再退出，退出码为 0。
- 一台电脑可以用不同的 `-name` 起多个 agent，模拟多台机器。

## 运行

需要 Go 1.27.4 或更高版本。

```bash
go build -o bin/ ./cmd/...
```

编出 `bin/server` 和 `bin/agent` 两个可执行文件。server 和 agent 都从环境变量 `MONITOR_TOKEN` 读 token，两边必须一样，没设置就直接退出。

```bash
# 终端 1：server，默认监听 :8080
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

server 的参数：

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-addr` | `:8080` | 监听地址，部署时用 `127.0.0.1:端口` 只监听本机 |
| `-db` | `tidewatch.db` | SQLite 数据库文件，不存在就新建 |
| `-pprof` | 关 | 在 `127.0.0.1:6060` 打开 pprof，只在本机压测时用 |

server 的环境变量：

| 环境变量 | 说明 |
| --- | --- |
| `MONITOR_TOKEN` | 必填，和 agent 的一样 |
| `TG_BOT_TOKEN` | 选填，Telegram bot 的 token |
| `TG_CHAT_ID` | 选填，告警发给哪个 Telegram 会话 |

`TG_BOT_TOKEN` 和 `TG_CHAT_ID` 都设了才发 Telegram，否则告警只写进 server 日志。日志版在本机验证过，Telegram 版在 VPS 上用真实的 bot 验证过（离线、恢复各收到一条）。

跑测试：

```bash
go test -race ./...
```

### 本机演示

```bash
export MONITOR_TOKEN=change-me
./bin/server &
./bin/agent -name web-1 > /tmp/web-1.log 2>&1 &
./bin/agent -name web-2 > /tmp/web-2.log 2>&1 &
./bin/agent -name db-1 > /tmp/db-1.log 2>&1 &
kill %3   # 停掉 web-2，30 秒后状态页上它变成离线
```

停掉 web-2 后约 3 分 30 秒到 3 分 40 秒（30 秒离线判定 + 3 分钟宽限期 + 最多 10 秒的检查间隔），server 日志里出现一次 `告警： web-2 离线`；再起 web-2，10 秒内出现 `告警： web-2 恢复在线`。

加上 SQLite 以后测得：macOS arm64 上 server 二进制 20 MB、agent 10 MB；Linux arm64 上 server 二进制 19.7 MB、agent 9.6 MB，线上运行时 server 约占 15.6 MB 内存（RSS），agent 约 10.5 MB。server 比加 SQLite 之前大了约 6.5 MB，主要是 SQLite 驱动。

## 压测

`cmd/loadgen` 模拟很多台 agent 同时上报，统计吞吐、P50、P99 和失败数。`cmd/loadgen/bench.sh` 每次用新的空库起 server，压一轮，再核对库里的行数。

```bash
go build -o bin/ ./cmd/...
cmd/loadgen/bench.sh ./bin/server 3 -n 1000 -every 5s -d 20s   # 1000 台，每 5 秒报一次
cmd/loadgen/bench.sh ./bin/server 3 -n 50 -every 0s -d 10s     # 50 个并发，发完一条马上发下一条
```

2026-12-19 的结果，三次取中位数，四个版本只差 `openDB` 里的数据库配置：

| | 改之前 | 只开 WAL | 只设单连接 | 两个都开（现在用的） |
| --- | --- | --- | --- | --- |
| 1000 台每 5 秒，P99 | 22.12 ms | 3.83 ms | 4.67 ms | 1.64 ms |
| 不停发，吞吐 | 1440 条/秒 | 15066 条/秒 | 3012 条/秒 | 20009 条/秒 |
| 不停发，P50 | 0.34 ms | 0.09 ms | 9.63 ms | 1.75 ms |
| 不停发，P99 | 932.59 ms | 78.23 ms | 105.16 ms | 11.19 ms |
| 不停发，失败（每次约 1.5 万条） | 5 | 0 | 0 | 0 |

- 测试条件：Apple M5（10 核）、macOS、Go 1.27.5，模拟器和 server 在同一台电脑上，会互相抢 CPU。macOS 的 `fsync` 不等硬盘真正写完，所以绝对数字不能直接套到 Linux 服务器上，这里比的是改之前和改之后。
- 瓶颈：压测时抓 goroutine 快照，50 个并发请求全部停在 SQLite 的 busy 等待里睡觉。数据库同一时刻只能有一个连接写，而 `*sql.DB` 默认不限连接数，没抢到锁的各睡各的，不排队，运气差的等满 5 秒后失败。
- WAL 让每次提交只需往日志末尾追加，不用反复新建、删除临时文件；单连接让请求在 Go 这边排队，不再抢锁。
- 不停发时 P50 变大，是因为改之前少数请求一直抢到锁，把 P50 拉低了，现在大家平均地排队。
- 单连接的代价：查询和写入排同一条队。1000 台正常上报、同时反复查一台机器 7 天的历史（约 12 万行，一次约 0.09 秒）时，上报的 P99 是 109 ms，只开 WAL 时是 2.3 ms。

## 部署

现在跑在一台 Ubuntu 24.04 arm64 的 VPS 上，server 和 agent 在同一台机器，用 systemd 管理，外面通过 Cloudflare Tunnel 访问：

```text
浏览器 ──https──> Cloudflare ──Tunnel──> cloudflared ──> server 127.0.0.1:18080 <── agent
```

- 交叉编译：`GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o bin/linux/ ./cmd/...`，静态链接，不挑 glibc 版本。SQLite 驱动用的是纯 Go 的 modernc.org/sqlite，所以能关掉 cgo 交叉编译。
- 程序放在 `/opt/tidewatch/`，systemd unit 见 [`deploy/`](deploy/)：`Restart=on-failure` 异常退出 5 秒后重启；`DynamicUser=yes` 用临时分配的无权限用户运行，不用 root。
- 数据库：unit 里加了 `StateDirectory=tidewatch`，systemd 会建好 `/var/lib/tidewatch` 并交给这次临时分配的用户，server 用 `-db /var/lib/tidewatch/tidewatch.db`。`DynamicUser` 下别的目录都是只读的，不这样配，server 会打不开数据库、反复重启。WAL 模式下旁边还有 `-wal` 和 `-shm` 两个文件，server 运行时不要只拷 `.db` 一个文件当备份。
- token 放在 `/etc/tidewatch/*.env`（权限 600，只有 root 能读），unit 用 `EnvironmentFile` 读进来，不写进 unit 文件和命令行（unit 文件谁都能读，命令行 `ps aux` 谁都能看到）。
- server 只监听 `127.0.0.1`，端口不对外开放，外面只能经过 Tunnel 访问，防火墙不用改。
- 更新：`deploy/deploy.sh <ssh 主机>` 编译、上传，把旧程序留一份 `.bak` 再替换和重启；出问题把 `.bak` 拷回去重启就是回滚。

## 接口

| 方法和路径 | 说明 |
| --- | --- |
| `POST /report` | agent 上报。token 不对回 401，JSON 解不开回 400，成功回 200 |
| `GET /api/status` | 所有机器最近一次的上报，JSON 对象，键是主机名 |
| `GET /` | 状态页 |
| `GET /api/history?host=web-1&from=…&to=…` | 某台机器一段时间内的历史，`from`、`to` 是 Unix 秒（含两端）。缺 `host` 或时间不是整数回 400，没有数据回 `[]`，超过 300 个点时均匀抽样 |
| `GET /history?host=web-1` | 趋势图页面 |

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

`/api/history` 返回数组，按时间从早到晚，每个元素形如 `{"ts": 1797345408, "cpu": 35.7, "mem": 15.6, "disk": 24.6, "load1": 1.55, "latency": {"ct": 146.3, "cu": 243.7, "cm": 195.5}}`，`ts` 是 server 收到这条上报的时间。

## 实现要点

- **用 gopsutil 采集**：跨平台，在 macOS 上也能开发和演示。在 Linux 上它读的是 `/proc`，比如内存使用率是 `(MemTotal − MemAvailable) / MemTotal`。
- **三网延迟并发测量**：每个测速点一个 goroutine，用 `net.DialTimeout` 测 TCP 连接耗时，`sync.WaitGroup` 等三个都结束，结果写进同一个 map 时用 `sync.Mutex` 加锁。三个同时测，最慢 2 秒就能拿到结果；一个接一个测的话最多要 6 秒。
- **上报和鉴权**：`http.Client` 设了 5 秒超时，server 卡住时 agent 不会一直等下去；上报失败只记日志，下一轮再试，不退出。server 核对 `Authorization: Bearer` 请求头，token 不对回 401，JSON 解不开回 400。token 从环境变量读，不写进代码和仓库。
- **并发安全**：`net/http` 每个请求都在单独的 goroutine 里处理，多个 agent 的上报和页面请求会同时读写同一个 map，所以读写都要先拿 `sync.Mutex`。我先故意不加锁，发现两个 agent 错开上报时 `go run -race` 测不出问题，改用 50 个并发 curl 同时请求才让 `-race` 报出数据竞争；加锁之后同样的测试不再报。
- **离线判定**：按 server 自己收到上报的时间（`time.Since`）判断，不用 agent 上报的 `timestamp`，这样 agent 机器的时钟不准也不会误判。
- **状态页**：用 `html/template` 渲染，主机名这类 agent 发来的字段会自动转义，`-name '<script>…'` 只会显示成文字，不会被浏览器执行。模板遍历 map 时按键排序，每次刷新行的顺序都不变。拿锁复制完数据就解锁，再往浏览器写页面，减少占锁的时间。
- **路由**：用 Go 1.22 起支持的带方法的路由，如 `POST /report`，方法不对自动回 405；`GET /{$}` 只匹配根路径，别的路径照常回 404。
- **告警只发一次**：用一个 `map[主机名]bool` 记住「已经发过离线告警」，只有状态变化（在线→离线、离线→在线）时才发。拿锁时只做判断、收集要发的消息，解锁以后再发网络请求，Telegram 慢的时候不会卡住上报和状态页。
- **后台检查和退出**：检查循环跑在单独的 goroutine 里，用 `time.Ticker` 加 `select` 等「到点了」或「该退出了」（`context` 结束），有测试保证 cancel 后 1 秒内退出，不会留下停不下来的 goroutine。
- **token 不进日志**：调 Telegram 出错时，Go 返回的错误文字里带着完整 URL，也就带着 bot token。发送函数用 `errors.As` 取出里面真正的原因再返回，日志里只有「超时」这类原因。
- **优雅退出**：agent 和 server 都用 `signal.NotifyContext` 接 Ctrl+C 和 `SIGTERM`。agent 做完当前一轮上报再退出；server 调 `http.Server.Shutdown`，不再接新连接、等正在处理的请求做完，`main` 等 `Shutdown` 返回后才结束。
- **宽限期**：Komari 是事件驱动的，连接断开后开一个 goroutine 睡一段时间，醒来再用连接编号判断期间有没有重连过。tidewatch 是轮询的，每轮都按最新的上报时间重新算，agent 回来以后上报时间自然更新，所以宽限期只是告警的门槛比页面离线的门槛再长 3 分钟，不需要额外的 goroutine 和连接编号。
- **SQLite 历史**：用纯 Go 的 modernc.org/sqlite（`database/sql` 接口），不依赖 cgo。表 `reports` 每条上报一行，三网延迟存成 JSON 字符串；建了 `(host, ts)` 索引，「某台机器 + 一段时间」的查询直接走索引。SQL 一律用 `?` 占位传参，不拼字符串。连接串设了 `busy_timeout(5000)`，库被锁住时最多等 5 秒；开了 WAL，连接数限成 1（原因见[压测](#压测)）。
- **写库放在解锁之后**：收到上报先在锁里更新内存，解锁以后再写库，写库慢不会卡住状态页；写库失败回 500，agent 那边记一条「上报失败」。
- **查询结果一定要关**：`rows` 用 `defer rows.Close()` 关掉。读到一半不关的话，它会一直占着唯一的数据库连接，之后的查询和写入都会卡住。
- **抽样**：一个时间段超过 300 行时，每隔 `行数/300+1` 行取一行，7 天约 12 万行也只返回 300 个点。代价是很短的尖峰可能正好被跳过。
- **清理旧数据**：后台 goroutine 每小时执行一次 `DELETE FROM reports WHERE ts < ?`（7 天前），写法和告警检查一样是 `Ticker` + `select` + `context`。只按 `ts` 删用不上 `(host, ts)` 索引，是全表扫描，几十万行的规模可以接受；删掉的空间会被之后的写入复用，文件不会一直变大。
- **pprof 不对外**：对外的 server 用自己建的 `http.ServeMux`，pprof 只注册在默认的 `http.DefaultServeMux` 上，加了 `-pprof` 才另外监听 `127.0.0.1:6060`，经 Cloudflare Tunnel 访问不到。
- **趋势图页面**：手写 SVG，没用图表库；用 `//go:embed` 把 `history.html` 编进二进制，部署时还是只传一个文件。
- **测试**：`httptest` 直接调 handler，表驱动覆盖没带 token、token 错、JSON 坏掉、正常上报，以及 `/api/status` 的状态码、`Content-Type` 和返回的机器；告警判断按时间顺序走 7 步，专门测「宽限期内回来不发」「离线不重复发」和「恢复后不重复发」，时长用常量相加来写，改宽限期时测试不用跟着改；曾抓到恢复后忘了改回状态、每 10 秒重复发「恢复在线」的 bug。历史部分每个测试在 `t.TempDir()` 里开一个新的临时库，测了写库、重启恢复、`/api/history` 的 5 种参数情况，以及清理的边界（正好 7 天前的那条不删）。
- **CI**：GitHub Actions 每次推送和 PR 都跑 `go vet` 和 `go test -race`。

## 目录结构

```text
cmd/agent/main.go           agent：采集、测延迟、定时上报
cmd/server/main.go          server：接收上报、/api/status、启动和优雅退出
cmd/server/page.go          server：状态页和离线判定
cmd/server/alert.go         server：掉线告警和 Telegram 发送
cmd/server/store.go         server：打开数据库、写上报、启动时恢复、清理旧数据
cmd/server/history.go       server：/api/history
cmd/server/historypage.go   server：/history 趋势图页面（嵌入 history.html）
cmd/server/history.html     趋势图页面的 HTML、CSS 和 JS
cmd/server/pprof.go         server：只在本机监听的 pprof
cmd/server/*_test.go        server 的测试
cmd/loadgen/                压测工具和压测脚本
internal/model/report.go    agent 和 server 共用的上报结构 Report
deploy/                     systemd unit 和更新用的部署脚本
.github/workflows/          CI
```

## 计划中

- 告警状态持久化：「已经发过离线告警」只记在内存里，server 重启后，仍然离线的机器会再发一次离线告警。
- 攒批写入：现在每条上报单独提交一次，改成攒一批放进一个事务，再用同样的条件压一次。
- 1 分钟汇总：长时间范围改用每分钟一行的汇总数据，同时存平均值和最大值，不再漏掉短的尖峰。
- Linux 版 agent 改成自己解析 `/proc`。
