#!/usr/bin/env bash
# 用法：cmd/loadgen/bench.sh <server 程序> <跑几次> <loadgen 的参数...>
# 每次都用新的空库起一个 server，压一轮，再数库里的行数，和成功数对照。
# 只监听 127.0.0.1，数据库放在临时目录，跑完就删。
set -euo pipefail

server=$1
times=$2
shift 2
export MONITOR_TOKEN=loadgen-local
for ((i = 1; i <= times; i++)); do
	dir=$(mktemp -d)
	"$server" -addr 127.0.0.1:18080 -db "$dir/bench.db" 2>"$dir/server.log" &
	pid=$!
	sleep 1
	printf '%s #%d %s\n' "$(basename "$server")" "$i" "$*"
	./bin/loadgen -server http://127.0.0.1:18080 "$@"
	kill "$pid"
	wait "$pid"
	echo "库里 $(sqlite3 "$dir/bench.db" 'SELECT COUNT(*) FROM reports') 行"
	rm -r "$dir"
done
