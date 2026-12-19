// loadgen 模拟很多台 agent 同时向 server 上报，统计吞吐、P50、P99 和失败数。
package main

import (
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"slices"
	"sync"
	"time"
)

// result 是一次上报的结果，err 为 nil 表示成功。
type result struct {
	took time.Duration
	err  error
}

// runAgent 模拟一台 agent：每隔 every 上报一次，过了 deadline 就不再发新的，返回每次上报的结果。
// every 为 0 时，发完一条马上发下一条。
func runAgent(client *http.Client, url, token, name string, every time.Duration, deadline time.Time) []result {
	var results []result
	next := time.Now().Add(rand.N(every + 1)) // 第一次上报随机错开；+1 是因为 rand.N(0) 会 panic
	for next.Before(deadline) {
		time.Sleep(time.Until(next))
		t0 := time.Now()
		err := post(client, url, token, fakeReport(name))
		results = append(results, result{time.Since(t0), err})
		next = t0.Add(every)
	}
	return results
}

// percentile 返回从小到大排好的 sorted 里第 p 百分位的值，p 是 0 到 100。
func percentile(sorted []time.Duration, p int) time.Duration {
	return sorted[(len(sorted)-1)*p/100]
}

func main() {
	server := flag.String("server", "http://127.0.0.1:8080", "server 地址")
	n := flag.Int("n", 1000, "模拟多少台 agent")
	every := flag.Duration("every", 5*time.Second, "每台隔多久上报一次，0 表示发完一条马上发下一条")
	d := flag.Duration("d", 30*time.Second, "压多久")
	flag.Parse()
	token := os.Getenv("MONITOR_TOKEN")
	if token == "" {
		log.Fatal("没有设置 MONITOR_TOKEN")
	}
	client := newClient(*n)
	url := *server + "/report"

	var all []result
	var mu sync.Mutex
	var wg sync.WaitGroup
	start := time.Now()
	deadline := start.Add(*d)
	for i := range *n {
		name := fmt.Sprintf("sim-%04d", i)
		wg.Add(1)
		go func() {
			defer wg.Done()
			rs := runAgent(client, url, token, name, *every, deadline)
			mu.Lock()
			all = append(all, rs...)
			mu.Unlock()
		}()
	}
	wg.Wait()
	elapsed := time.Since(start)

	var took []time.Duration
	var errs []error
	for _, r := range all {
		if r.err != nil {
			errs = append(errs, r.err)
		} else {
			took = append(took, r.took)
		}
	}
	slices.Sort(took)
	printResult(took, errs, elapsed)
}
