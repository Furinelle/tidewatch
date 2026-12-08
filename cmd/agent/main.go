package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/Furinelle/tidewatch/internal/model"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
)

// collect 采集本机的状态，name 是上报用的主机名。
func collect(name string) (model.Report, error) {
	var rep model.Report
	percents, err := cpu.Percent(time.Second, false)
	if err != nil {
		return rep, err
	}
	vm, err := mem.VirtualMemory()
	if err != nil {
		return rep, err
	}
	du, err := disk.Usage("/")
	if err != nil {
		return rep, err
	}
	load1, err := load.Avg()
	if err != nil {
		return rep, err
	}
	uptime, err := host.Uptime()
	if err != nil {
		return rep, err
	}
	rep = model.Report{Hostname: name, CPU: percents[0], Mem: vm.UsedPercent, Disk: du.UsedPercent, Load1: load1.Load1, Uptime: uptime, Timestamp: time.Now().Unix()}
	return rep, nil
}

var targets = map[string]string{
	"ct": "gd-ct-v4.ip.zstaticcdn.com:80",
	"cu": "gd-cu-v4.ip.zstaticcdn.com:80",
	"cm": "gd-cm-v4.ip.zstaticcdn.com:80",
}

// measureLatency 同时测三网的 TCP 连接耗时，返回 键 → 毫秒；测不通的不放键。
func measureLatency() map[string]float64 {
	lat := make(map[string]float64)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for key, addr := range targets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			start := time.Now()
			conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
			if err != nil {
				return
			}
			conn.Close()
			ms := float64(time.Since(start).Microseconds()) / 1000
			mu.Lock()
			lat[key] = ms
			mu.Unlock()
		}()
	}
	wg.Wait()
	return lat
}

// send 把 rep 编码成 JSON，带上 token POST 到 url。server 没回 200 也算失败。
func send(client *http.Client, url, token string, rep model.Report) error {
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
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server 返回 %s", resp.Status)
	}
	return nil
}
func main() {
	name := flag.String("name", "", "上报用的主机名")
	server := flag.String("server", "http://localhost:8080", "server地址")
	flag.Parse()
	token := os.Getenv("MONITOR_TOKEN")
	if token == "" {
		log.Fatal("没有设置 MONITOR_TOKEN")
	}
	if *name == "" {
		n, err := os.Hostname()
		if err != nil {
			log.Fatal(err)
		}
		*name = n
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	client := &http.Client{Timeout: 5 * time.Second}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		rep, err := collect(*name)
		if err != nil {
			log.Println("采集失败：", err)
		} else {
			rep.Latency = measureLatency()
			err = send(client, *server+"/report", token, rep)
			if err != nil {
				log.Println("上报失败：", err)
			} else {
				log.Printf("已上报：CPU %.1f%%，内存 %.1f%%", rep.CPU, rep.Mem)
			}
		}
		select {
		case <-ctx.Done():
			log.Println("收到退出信号，退出")
			return
		case <-ticker.C:
		}
	}
}
