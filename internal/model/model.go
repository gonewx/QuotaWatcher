// Package model 定义各包共享的数据类型。
package model

import "time"

// Account 是从本地文件读出的账号身份（不含任何凭证）。Key 为空表示未识别。
type Account struct {
	Key   string `json:"key"`
	Email string `json:"email"`
	Plan  string `json:"plan"`
}

// QuotaWindow 是一个配额窗口，统一使用"已用百分比"口径。
type QuotaWindow struct {
	Key         string     `json:"key"`
	Group       string     `json:"group"`
	Label       string     `json:"label"`
	Kind        string     `json:"kind"` // "5h" | "week" | ""
	Hint        string     `json:"hint"`
	UsedPercent float64    `json:"usedPercent"`
	ResetsAt    *time.Time `json:"resetsAt"`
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
