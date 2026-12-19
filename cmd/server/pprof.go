package main

import (
	"log"
	"net/http"
	_ "net/http/pprof" // 路由注册在 http.DefaultServeMux 上；对外的 server 用的是 main 里自己建的 mux，不会带上它们
	"runtime"
)

// servePprof 在本机 6060 端口提供 pprof，只有启动时加了 -pprof 才调用。
// 地址写死成 127.0.0.1，别的机器和 Cloudflare Tunnel 都访问不到。
func servePprof() {
	runtime.SetBlockProfileRate(10_000)  // 平均每阻塞 10 微秒记一次
	runtime.SetMutexProfileFraction(100) // 每 100 次锁竞争记一次
	log.Println("pprof 在 http://127.0.0.1:6060/debug/pprof/")
	log.Println(http.ListenAndServe("127.0.0.1:6060", nil))
}
