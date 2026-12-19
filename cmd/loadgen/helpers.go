package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"time"

	"github.com/Furinelle/tidewatch/internal/model"
)

// newClient 返回 n 台模拟 agent 共用的 http.Client。
// 默认每个地址只留 2 条空闲连接，并发多了会不停地断开重连，所以放大到 n 条。
// 超时比 server 的 busy_timeout（5 秒）长，这样等锁失败会以 500 的形式回来，成功数和库里的行数才对得上。
func newClient(n int) *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.MaxIdleConns = n
	tr.MaxIdleConnsPerHost = n
	return &http.Client{Transport: tr, Timeout: 30 * time.Second}
}

// fakeReport 造一条 name 的上报，大小和真实的差不多。
func fakeReport(name string) model.Report {
	return model.Report{
		Hostname:  name,
		CPU:       rand.Float64() * 100,
		Mem:       rand.Float64() * 100,
		Disk:      42.5,
		Load1:     rand.Float64() * 4,
		Uptime:    3600,
		Timestamp: time.Now().Unix(),
		Latency:   map[string]float64{"ct": 5.9, "cu": 8.9, "cm": 6.6},
	}
}

// post 把 rep 上报给 url，server 没回 200 也算失败。
func post(client *http.Client, url, token string, rep model.Report) error {
	body, err := json.Marshal(rep)
	if err != nil {
		return err
	}
	req, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	// 响应体读完再关，这条连接才能留给下一次请求用。
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server 返回 %s", resp.Status)
	}
	return nil
}

// printResult 打印一轮压测的结果。took 是成功请求的耗时，已经从小到大排好。
func printResult(took []time.Duration, errs []error, elapsed time.Duration) {
	fmt.Printf("用时 %.1f 秒，成功 %d，失败 %d，吞吐 %.0f 条/秒", elapsed.Seconds(), len(took), len(errs), float64(len(took))/elapsed.Seconds())
	if len(took) > 0 {
		fmt.Printf("，P50 %.2f ms，P99 %.2f ms，最慢 %.2f ms", ms(percentile(took, 50)), ms(percentile(took, 99)), ms(took[len(took)-1]))
	}
	fmt.Println()
	if len(errs) > 0 {
		fmt.Println("第一个错误：", errs[0])
	}
}

func ms(d time.Duration) float64 {
	return float64(d.Microseconds()) / 1000
}
