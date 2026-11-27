// Package store 持久化实例列表与应用设置（config.json）。
package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"quotawatcher/internal/fsutil"
	"quotawatcher/internal/model"
	"quotawatcher/internal/paths"
	"quotawatcher/internal/provider"
)

// Settings 是应用全局设置。
type Settings struct {
	IntervalMin int               `json:"intervalMin"` // 0 = 仅手动
	WarnPercent float64           `json:"warnPercent"`
	CritPercent float64           `json:"critPercent"`
	Binaries    map[string]string `json:"binaries"` // providerID → 可执行文件路径
	OpenAtLogin bool              `json:"openAtLogin"`
	KeepInTray  bool              `json:"keepInTray"`

	WidgetEnabled       bool                `json:"widgetEnabled"`
	WidgetOpacity       int                 `json:"widgetOpacity"` // 40–100
	WidgetHintDismissed bool                `json:"widgetHintDismissed"`
	WidgetPins          map[string][]string `json:"widgetPins"`   // 悬浮窗自选：行键 → 窗口键
	ResetDisplay        string              `json:"resetDisplay"` // countdown | absolute | both
}

// ResetDisplayModes 是看板重置时间的显示方式。
var ResetDisplayModes = []string{"countdown", "absolute", "both"}

// IntervalOptions 是允许的刷新间隔（分钟），0 表示仅手动。
var IntervalOptions = []int{0, 5, 10, 15, 30, 60, 120}

// DefaultSettings 返回默认设置。
func DefaultSettings() Settings {
	return Settings{IntervalMin: 15, WarnPercent: 50, CritPercent: 80, Binaries: map[string]string{}, KeepInTray: true,
		WidgetEnabled: true, WidgetOpacity: 80, WidgetPins: map[string][]string{}, ResetDisplay: "both"}
}

// ValidInstanceInterval 判断实例级间隔是否合法（-1 = 跟随全局）。
func ValidInstanceInterval(m int) bool { return m == -1 || slices.Contains(IntervalOptions, m) }

// EffectiveInterval 返回实例实际刷新间隔，0 表示仅手动。
func EffectiveInterval(inst model.Instance, set Settings) time.Duration {
	m := inst.IntervalMin
	if m < 0 {
		m = set.IntervalMin
	}
	return time.Duration(m) * time.Minute
}

type config struct {
	Instances []model.Instance `json:"instances"`
	Settings  Settings         `json:"settings"`
}

// Store 是线程安全的配置存储。
type Store struct {
	mu   sync.Mutex
	path string
	cfg  config
}

// Open 读取配置（不存在则用默认值），并补入存在的默认位置实例。
func Open(path string) (*Store, error) {
	s := &Store{path: path, cfg: config{Settings: DefaultSettings()}}
	b, err := os.ReadFile(path)
	switch {
	case err == nil:
		b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}) // 记事本等编辑器保存的 UTF-8 BOM
		if err := json.Unmarshal(b, &s.cfg); err != nil {
			return nil, fmt.Errorf("配置文件损坏：%w", err)
		}
		if s.cfg.Settings.Binaries == nil {
			s.cfg.Settings.Binaries = map[string]string{}
		}
		if s.cfg.Settings.WidgetPins == nil {
			s.cfg.Settings.WidgetPins = map[string][]string{}
		}
	case !os.IsNotExist(err):
		return nil, err
	}
	if s.ensureDefaults() {
		if err := s.save(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *Store) ensureDefaults() bool {
	changed := false
	for _, p := range provider.All() {
		for i, dir := range p.DefaultDirs() {
			id, real, err := paths.InstanceID(p.ID(), dir)
			if err != nil || s.find(id) >= 0 {
				continue
			}
			name := "默认"
			if i > 0 {
				name = filepath.Base(real)
			}
			s.cfg.Instances = append(s.cfg.Instances, model.Instance{ID: id, Provider: p.ID(), Dir: real, Name: name, IsDefault: true, IntervalMin: -1})
			changed = true
		}
	}
	return changed
}

func (s *Store) find(id string) int {
	return slices.IndexFunc(s.cfg.Instances, func(i model.Instance) bool { return i.ID == id })
}

func (s *Store) save() error {
	b, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(s.path, b, 0o600)
}

// Instances 返回实例列表副本。
func (s *Store) Instances() []model.Instance {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.cfg.Instances)
}

// Add 手动添加实例。
func (s *Store) Add(providerID, dir, name string) (model.Instance, error) {
	p, ok := provider.Get(providerID)
	if !ok {
		return model.Instance{}, fmt.Errorf("未知提供商：%s", providerID)
	}
	if err := p.ValidateDir(dir); err != nil {
		return model.Instance{}, err
	}
	id, real, err := paths.InstanceID(providerID, dir)
	if err != nil {
		return model.Instance{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.find(id); i >= 0 {
		return model.Instance{}, fmt.Errorf("该目录已添加（%s）", s.cfg.Instances[i].Name)
	}
	if name == "" {
		name = filepath.Base(real)
	}
	inst := model.Instance{ID: id, Provider: providerID, Dir: real, Name: name, IntervalMin: -1}
	s.cfg.Instances = append(s.cfg.Instances, inst)
	if err := s.save(); err != nil {
		s.cfg.Instances = s.cfg.Instances[:len(s.cfg.Instances)-1]
		return model.Instance{}, err
	}
	return inst, nil
}

// Update 修改实例（重命名、停用、间隔）。
func (s *Store) Update(id string, fn func(*model.Instance)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.find(id)
	if i < 0 {
		return errors.New("实例不存在")
	}
	fn(&s.cfg.Instances[i])
	return s.save()
}

// Remove 删除手动添加的实例。
func (s *Store) Remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.find(id)
	if i < 0 {
		return errors.New("实例不存在")
	}
	if s.cfg.Instances[i].IsDefault {
		return errors.New("默认位置的实例不能删除，可停用")
	}
	s.cfg.Instances = slices.Delete(s.cfg.Instances, i, i+1)
	return s.save()
}

// Settings 返回设置副本。
func (s *Store) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	set := s.cfg.Settings
	set.Binaries = make(map[string]string, len(s.cfg.Settings.Binaries))
	for k, v := range s.cfg.Settings.Binaries {
		set.Binaries[k] = v
	}
	set.WidgetPins = make(map[string][]string, len(s.cfg.Settings.WidgetPins))
	for k, v := range s.cfg.Settings.WidgetPins {
		set.WidgetPins[k] = slices.Clone(v)
	}
	return set
}

// SaveSettings 校验并保存设置。
func (s *Store) SaveSettings(set Settings) error {
	if !slices.Contains(IntervalOptions, set.IntervalMin) {
		return fmt.Errorf("刷新间隔无效：%d 分钟", set.IntervalMin)
	}
	if set.WarnPercent < 0 || set.CritPercent > 100 || set.WarnPercent >= set.CritPercent {
		return errors.New("阈值无效：需满足 0 ≤ 警告 < 严重 ≤ 100")
	}
	if set.WidgetOpacity < 40 || set.WidgetOpacity > 100 {
		return errors.New("悬浮窗不透明度需在 40–100 之间")
	}
	if !slices.Contains(ResetDisplayModes, set.ResetDisplay) {
		return fmt.Errorf("重置时间显示方式无效：%s", set.ResetDisplay)
	}
	if set.Binaries == nil {
		set.Binaries = map[string]string{}
	}
	if set.WidgetPins == nil {
		set.WidgetPins = map[string][]string{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.Settings = set
	return s.save()
}
