#!/usr/bin/env bash
# 用法：deploy/deploy.sh <ssh 别名>
# 交叉编译 server 和 agent，传到机器上，旧程序留一份 .bak，换上新程序后重启服务。
# 只管更新；第一次安装（建目录、写 env 文件、装 unit）是手动做的。
set -euo pipefail

host=$1
cd "$(dirname "$0")/.."
GOOS=linux GOARCH="${GOARCH:-arm64}" CGO_ENABLED=0 go build -o bin/linux/ ./cmd/...
scp bin/linux/server bin/linux/agent "$host":/tmp/
ssh "$host" 'set -e
cd /opt/tidewatch
sudo cp -a server server.bak
sudo cp -a agent agent.bak
sudo install -m 755 /tmp/server /tmp/agent /opt/tidewatch/
rm /tmp/server /tmp/agent
sudo systemctl restart tidewatch-server tidewatch-agent
systemctl is-active tidewatch-server tidewatch-agent'
