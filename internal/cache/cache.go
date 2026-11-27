// Package cache 保存每个实例最近一次刷新结果（state/<id>.json）。
package cache

import (
	"encoding/json"
	"os"
	"time"

	"quotawatcher/internal/fsutil"
	"quotawatcher/internal/model"
	"quotawatcher/internal/paths"
	"quotawatcher/internal/runner"
)

// Entry 是一个实例的缓存结果。
type Entry struct {
	InstanceID  string              `json:"instanceId"`
	Account     model.Account       `json:"account"`
	Windows     []model.QuotaWindow `json:"windows"`
	RawFallback string              `json:"rawFallback"`
	FetchedAt   *time.Time          `json:"fetchedAt"`
	LastError   *runner.Error       `json:"lastError"`
	LastErrorAt *time.Time          `json:"lastErrorAt"`
}

// Load 读取缓存；不存在时返回零值。
func Load(id string) (Entry, error) {
	b, err := os.ReadFile(paths.StatePath(id))
	if os.IsNotExist(err) {
		return Entry{InstanceID: id}, nil
	}
	if err != nil {
		return Entry{InstanceID: id}, err
	}
	var e Entry
	if err := json.Unmarshal(b, &e); err != nil {
		return Entry{InstanceID: id}, err
	}
	return e, nil
}

// Save 原子写入缓存。
func Save(e Entry) error {
	b, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(paths.StatePath(e.InstanceID), b, 0o600)
}

// ApplySuccess 用成功结果整体替换窗口并清除错误。
func ApplySuccess(e Entry, acc model.Account, r model.ParseResult, at time.Time) Entry {
	e.Account, e.Windows, e.RawFallback = acc, r.Windows, r.RawFallback
	e.FetchedAt, e.LastError, e.LastErrorAt = &at, nil, nil
	return e
}

// ApplyFailure 记录错误，保留上次成功的数据。
func ApplyFailure(e Entry, err *runner.Error, at time.Time) Entry {
	e.LastError, e.LastErrorAt = err, &at
	return e
}

// PickAccount 选择本次刷新的账号：读取失败（如文件正被 CLI 写入）时沿用上次的账号。
func PickAccount(prev, read model.Account, err error) model.Account {
	if err != nil {
		return prev
	}
	return read
}
