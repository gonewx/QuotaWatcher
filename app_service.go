package main

import (
	"context"
	"errors"
	"log"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"quotawatcher/internal/board"
	"quotawatcher/internal/cache"
	"quotawatcher/internal/model"
	"quotawatcher/internal/paths"
	"quotawatcher/internal/provider"
	"quotawatcher/internal/runner"
	"quotawatcher/internal/scheduler"
	"quotawatcher/internal/store"
	"quotawatcher/internal/widget"
)

// BoardChanged 在看板数据变化时广播给页面。
var BoardChanged = mygo.NewEvent[board.Board]("boardChanged")

// app 持有后端状态；Service 是它暴露给前端的绑定。
type app struct {
	store  *store.Store
	runner atomic.Pointer[runner.Runner]
	shell  runner.ShellPath // 保存设置会重建 runner，PATH 缓存独立保留
	sched  *scheduler.Scheduler

	ui widgetUI

	mu        sync.Mutex
	debounce  *time.Timer
	listeners []func(board.Board)
}

func newApp() (*app, error) {
	st, err := store.Open(paths.ConfigFile())
	if err != nil {
		return nil, err
	}
	a := &app{store: st}
	a.applyRunner(st.Settings())
	a.sched = scheduler.New(a.fetch, 2, time.Now)
	a.sched.OnChange(a.scheduleRebuild)
	a.syncScheduler()
	return a, nil
}

func (a *app) applyRunner(set store.Settings) {
	a.runner.Store(&runner.Runner{BinaryOverrides: set.Binaries, Timeout: runner.DefaultTimeout, Shell: &a.shell})
}

func (a *app) syncScheduler() {
	set := a.store.Settings()
	insts := a.store.Instances()
	iv := map[string]time.Duration{}
	for _, in := range insts {
		iv[in.ID] = store.EffectiveInterval(in, set)
	}
	a.sched.SetInstances(insts, iv)
}

// fetch 是调度器的 Fetcher：运行 CLI，写缓存。
func (a *app) fetch(ctx context.Context, inst model.Instance) {
	p, ok := provider.Get(inst.Provider)
	if !ok {
		return
	}
	entry, err := cache.Load(inst.ID)
	if err != nil {
		log.Printf("读取缓存 %s 失败：%v", inst.ID, err)
	}
	entry.InstanceID = inst.ID
	res, err := a.runner.Load().Fetch(ctx, p, inst.Dir, time.Now())
	// 运行之后再读账号：agy 的账号取自本次运行日志
	read, accErr := p.ReadAccount(inst.Dir)
	if accErr != nil {
		log.Printf("读取账号 %s 失败：%v", inst.Dir, accErr)
	}
	acc := cache.PickAccount(entry.Account, read, accErr)
	if err == nil && res.Account != nil {
		acc = *res.Account // CLI 输出自带账号（Codex）
	}
	now := time.Now()
	if err != nil {
		var re *runner.Error
		if !errors.As(err, &re) {
			re = &runner.Error{Kind: runner.KindExit, Msg: err.Error()}
		}
		entry = cache.ApplyFailure(entry, re, now)
		if re.Kind == runner.KindNotLoggedIn {
			// 未登录时反复运行 CLI 没有意义（agy 还会尝试打开浏览器登录）：暂停自动刷新，等用户登录后手动刷新
			a.sched.SetPaused(inst.ID, true)
		}
	} else {
		entry = cache.ApplySuccess(entry, acc, res, now)
		a.sched.SetPaused(inst.ID, false)
	}
	if err := cache.Save(entry); err != nil {
		log.Printf("写缓存 %s 失败：%v", inst.ID, err)
	}
}

func (a *app) buildBoard() board.Board {
	set := a.store.Settings()
	running := a.sched.Running()
	var in []board.Input
	for _, inst := range a.store.Instances() {
		e, _ := cache.Load(inst.ID)
		in = append(in, board.Input{Instance: inst, Entry: e, Interval: store.EffectiveInterval(inst, set), Refreshing: running[inst.ID]})
	}
	b := board.Build(in, set, time.Now())
	widget.Annotate(&b, set.WidgetPins)
	return b
}

// scheduleRebuild 去抖 100ms 后重建看板并通知页面与托盘。
func (a *app) scheduleRebuild() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.debounce != nil {
		a.debounce.Stop()
	}
	a.debounce = time.AfterFunc(100*time.Millisecond, a.rebuildNow)
}

func (a *app) rebuildNow() {
	b := a.buildBoard()
	_ = BoardChanged.Broadcast(b)
	_ = WidgetChanged.Broadcast(a.widgetData(b))
	a.mu.Lock()
	ls := append([]func(board.Board){}, a.listeners...)
	a.mu.Unlock()
	for _, fn := range ls {
		fn(b)
	}
}

func (a *app) onBoard(fn func(board.Board)) {
	a.mu.Lock()
	a.listeners = append(a.listeners, fn)
	a.mu.Unlock()
}

// start 启动调度与每分钟重建（陈旧、重置推测随时间变化）。
func (a *app) start(ctx context.Context) {
	a.sched.Start(ctx)
	go func() {
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				a.scheduleRebuild()
			}
		}
	}()
}

// ---- 绑定到前端的服务 ----

// Service 是前端调用的后端接口。
type Service struct{ a *app }

// InstanceView 是实例管理页的一行。
type InstanceView struct {
	ID                   string     `json:"id"`
	Provider             string     `json:"provider"`
	ProviderName         string     `json:"providerName"`
	Dir                  string     `json:"dir"`
	Name                 string     `json:"name"`
	IsDefault            bool       `json:"isDefault"`
	Disabled             bool       `json:"disabled"`
	IntervalMin          int        `json:"intervalMin"`
	EffectiveIntervalMin int        `json:"effectiveIntervalMin"`
	AccountEmail         string     `json:"accountEmail"`
	AccountPlan          string     `json:"accountPlan"`
	FetchedAt            *time.Time `json:"fetchedAt"`
	LastError            string     `json:"lastError"`
	Refreshing           bool       `json:"refreshing"`
}

// ProviderInfo 描述一个提供商。
type ProviderInfo struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	BinaryName  string   `json:"binaryName"`
	DefaultDirs []string `json:"defaultDirs"`
}

// Board 返回当前看板。
func (s *Service) Board() board.Board { return s.a.buildBoard() }

// Instances 返回全部实例。
func (s *Service) Instances() []InstanceView {
	set := s.a.store.Settings()
	running := s.a.sched.Running()
	var out []InstanceView
	for _, in := range s.a.store.Instances() {
		out = append(out, s.a.view(in, set, running))
	}
	return out
}

func (a *app) view(in model.Instance, set store.Settings, running map[string]bool) InstanceView {
	v := InstanceView{ID: in.ID, Provider: in.Provider, Dir: paths.Display(in.Dir), Name: in.Name, IsDefault: in.IsDefault,
		Disabled: in.Disabled, IntervalMin: in.IntervalMin, Refreshing: running[in.ID],
		EffectiveIntervalMin: int(store.EffectiveInterval(in, set) / time.Minute)}
	if p, ok := provider.Get(in.Provider); ok {
		v.ProviderName = p.Name()
	}
	if e, err := cache.Load(in.ID); err == nil {
		v.AccountEmail, v.AccountPlan, v.FetchedAt = e.Account.Email, e.Account.Plan, e.FetchedAt
		if e.LastError != nil && (e.FetchedAt == nil || (e.LastErrorAt != nil && e.LastErrorAt.After(*e.FetchedAt))) {
			v.LastError = e.LastError.Msg
		}
	}
	return v
}

// Providers 返回可选提供商。
func (s *Service) Providers() []ProviderInfo {
	var out []ProviderInfo
	for _, p := range provider.All() {
		out = append(out, ProviderInfo{ID: p.ID(), Name: p.Name(), BinaryName: p.BinaryName(), DefaultDirs: p.DefaultDirs()})
	}
	return out
}

// AddInstance 手动添加一个配置目录，并立即刷新它。
func (s *Service) AddInstance(providerID, dir, name string) (InstanceView, error) {
	inst, err := s.a.store.Add(providerID, paths.Expand(dir), name)
	if err != nil {
		return InstanceView{}, err
	}
	s.a.syncScheduler()
	s.a.sched.RefreshNow(inst.ID)
	s.a.scheduleRebuild()
	return s.a.view(inst, s.a.store.Settings(), s.a.sched.Running()), nil
}

// RenameInstance 修改显示名。
func (s *Service) RenameInstance(id, name string) error {
	if name == "" {
		return errors.New("名称不能为空")
	}
	return s.update(id, func(i *model.Instance) { i.Name = name })
}

// SetInstanceEnabled 启用或停用实例。
func (s *Service) SetInstanceEnabled(id string, enabled bool) error {
	if err := s.update(id, func(i *model.Instance) { i.Disabled = !enabled }); err != nil {
		return err
	}
	if enabled {
		s.a.sched.RefreshNow(id)
	}
	return nil
}

// SetInstanceInterval 设置实例刷新间隔（分钟）：-1 跟随全局，0 仅手动。
func (s *Service) SetInstanceInterval(id string, minutes int) error {
	if !store.ValidInstanceInterval(minutes) {
		return errors.New("刷新间隔无效")
	}
	return s.update(id, func(i *model.Instance) { i.IntervalMin = minutes })
}

func (s *Service) update(id string, fn func(*model.Instance)) error {
	if err := s.a.store.Update(id, fn); err != nil {
		return err
	}
	s.a.syncScheduler()
	s.a.scheduleRebuild()
	return nil
}

// RemoveInstance 删除手动添加的实例及其缓存。
func (s *Service) RemoveInstance(id string) error {
	if err := s.a.store.Remove(id); err != nil {
		return err
	}
	_ = os.Remove(paths.StatePath(id))
	s.a.syncScheduler()
	s.a.scheduleRebuild()
	return nil
}

// Refresh 立即刷新指定实例；空列表表示全部。
func (s *Service) Refresh(ids []string) { s.a.sched.RefreshNow(ids...) }

// Settings 返回设置；开机自启取系统中的实际状态。
func (s *Service) Settings() store.Settings {
	set := s.a.store.Settings()
	set.OpenAtLogin = loginItemEnabled()
	return set
}

// SaveSettings 保存设置并应用。
func (s *Service) SaveSettings(set store.Settings) error {
	wantLogin := set.OpenAtLogin
	if mygo.IsDev() {
		// 配置与正式版共用，开发版不改动其中的开机自启
		set.OpenAtLogin = s.a.store.Settings().OpenAtLogin
	}
	if err := s.a.store.SaveSettings(set); err != nil {
		return err
	}
	s.a.applyRunner(set)
	s.a.syncScheduler()
	s.a.scheduleRebuild()
	return applyLoginItem(mygo.IsDev(), wantLogin, loginItemEnabled(), mygo.App.SetOpenAtLogin)
}

// Version 返回当前运行的应用版本（如 "0.1.2"）；未打包运行时为空。
func (s *Service) Version() string { return mygo.App.Version() }

// CheckForUpdates 打开与托盘"检查更新…"相同的更新检查窗口。
func (s *Service) CheckForUpdates() { checkForUpdates() }

// versionLabel 是给人看的版本文本：打包版为 "v0.1.2"，未打包运行时为 "开发版"。
func versionLabel() string {
	if v := mygo.App.Version(); v != "" {
		return "v" + v
	}
	return "开发版"
}
