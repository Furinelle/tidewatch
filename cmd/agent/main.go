package main

import (
	"fmt"
	"log"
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

func main() {
	rep, err := collect("test")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%+v\n", rep)
}
