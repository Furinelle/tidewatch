package model

// Report 是 agent 每次上报的数据，agent 和 server 共用这个结构。
type Report struct {
	Hostname  string             `json:"hostname"`
	CPU       float64            `json:"cpu"`
	Mem       float64            `json:"mem"`
	Disk      float64            `json:"disk"`
	Load1     float64            `json:"load1"`
	Uptime    uint64             `json:"uptime"`
	Timestamp int64              `json:"timestamp"`
	Latency   map[string]float64 `json:"latency"`
}
