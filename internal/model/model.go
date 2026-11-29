// Package model 定义各包共享的数据类型。
package model

import "time"

// Account 是从本地文件读出的账号身份（不含任何凭证）。Key 为空表示未识别。
type Account struct {
	Key   string `json:"key"`
	Email string `json:"email"`
	Plan  string `json:"plan"`
}

// 指标类型：决定一个窗口用哪些字段、怎样显示与告警。
const (
	TypePercent = ""        // 已用百分比 + 重置时间（AI 工具的订阅配额）
	TypeBalance = "balance" // 余额 + 单位 + 可选每小时消耗（如 Colab 计算单元）
	TypeCount   = "count"   // 计数，只显示不告警（如 Colab 当前分配的运行时数量）
)

// QuotaWindow 是一项指标。Type 为空时是"已用百分比"窗口（旧缓存即此类）；
// 其他类型使用 Value/Unit/RatePerHour，不使用 UsedPercent/ResetsAt。
type QuotaWindow struct {
	Key         string     `json:"key"`
	Group       string     `json:"group"`
	Label       string     `json:"label"`
	Kind        string     `json:"kind"` // "5h" | "week" | ""
	Type        string     `json:"type,omitempty"`
	Hint        string     `json:"hint"`
	UsedPercent float64    `json:"usedPercent"`
	ResetsAt    *time.Time `json:"resetsAt"`
	Value       float64    `json:"value,omitempty"`
	Unit        string     `json:"unit,omitempty"`
	RatePerHour float64    `json:"ratePerHour,omitempty"` // 余额的每小时消耗，0 表示当前不在消耗
	Order       int        `json:"order"`
}

// ParseResult 是一次 CLI 输出的解析结果。RawFallback 在无法识别任何窗口时保存原文片段。
type ParseResult struct {
	Windows     []QuotaWindow `json:"windows"`
	RawFallback string        `json:"rawFallback"`
	Account     *Account      `json:"-"` // CLI 输出中自带的账号（如 Codex），优先于 ReadAccount
}

// Instance 是一个提供商的一个配置目录。
type Instance struct {
	ID          string `json:"id"`
	Provider    string `json:"provider"`
	Dir         string `json:"dir"`
	Name        string `json:"name"`
	IsDefault   bool   `json:"isDefault"`
	Disabled    bool   `json:"disabled"`
	IntervalMin int    `json:"intervalMin"` // -1 跟随全局，0 仅手动
}
