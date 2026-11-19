package backend

// ReqScanNow 手动触发一轮「扫描 + 入队」
type ReqScanNow struct {
	// Force=true 时忽略「已有字幕 / 下载时间窗 / 跳过中文」等规则，全库重新下载（会覆盖已有字幕），
	// 并且只按本程序配置的目录扫描，不受 Emby 片单限制
	Force bool `json:"force"`
}

// ReplyScanNow 手动扫描的启动结果
type ReplyScanNow struct {
	Status  string `json:"status"`  // running / already_running
	Message string `json:"message"` // 说明，直接给界面用
}

// ReplyScanStatus 手动扫描的运行状态
type ReplyScanStatus struct {
	Running  bool   `json:"running"`
	Forced   bool   `json:"forced"`
	QueueLen int    `json:"queue_len"`
	LastErr  string `json:"last_err,omitempty"`
}
