// Package scheduler 按实例刷新间隔调度 CLI 查询，并限制并发。
package scheduler

import (
	"context"
	"sync"
	"time"

	"quotawatcher/internal/model"
)

// Fetcher 执行一次实例刷新（运行 CLI、写缓存）。它自行处理错误。
type Fetcher func(ctx context.Context, inst model.Instance)

// TickInterval 是检查到期实例的周期。
const TickInterval = 30 * time.Second

// Scheduler 管理定时与手动刷新。
type Scheduler struct {
	Timeout time.Duration // 单次刷新的上限，默认 70s（Runner 自身 60s 超时之外的保险）

	fetch Fetcher
	sem   chan struct{}
	now   func() time.Time
	wg    sync.WaitGroup

	mu          sync.Mutex
	ctx         context.Context
	insts       map[string]model.Instance
	order       []string
	intervals   map[string]time.Duration
	lastAttempt map[string]time.Time
	running     map[string]bool
	paused      map[string]bool // 需要用户处理（如未登录）的实例：不自动刷新，只响应手动刷新
	listeners   []func()
}

// New 创建调度器。
func New(fetch Fetcher, concurrency int, now func() time.Time) *Scheduler {
	if concurrency < 1 {
		concurrency = 1
	}
	if now == nil {
		now = time.Now
	}
	return &Scheduler{
		Timeout: 70 * time.Second, fetch: fetch, sem: make(chan struct{}, concurrency), now: now,
		ctx: context.Background(), insts: map[string]model.Instance{}, intervals: map[string]time.Duration{},
		lastAttempt: map[string]time.Time{}, running: map[string]bool{}, paused: map[string]bool{},
	}
}

// SetInstances 替换实例与各自有效间隔（0 = 仅手动），保留上次尝试时间。
func (s *Scheduler) SetInstances(insts []model.Instance, intervals map[string]time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.insts = map[string]model.Instance{}
	s.order = s.order[:0]
	for _, in := range insts {
		s.insts[in.ID] = in
		s.order = append(s.order, in.ID)
	}
	s.intervals = intervals
}

// SetPaused 暂停或恢复实例的自动刷新；手动刷新（RefreshNow）不受影响。
// 暂停状态与实例列表无关，SetInstances 不会清除它。
func (s *Scheduler) SetPaused(id string, paused bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if paused {
		s.paused[id] = true
	} else {
		delete(s.paused, id)
	}
}

// Paused 报告实例的自动刷新是否已暂停。
func (s *Scheduler) Paused(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.paused[id]
}

// OnChange 注册运行状态变化回调（刷新开始、结束）。
func (s *Scheduler) OnChange(fn func()) {
	s.mu.Lock()
	s.listeners = append(s.listeners, fn)
	s.mu.Unlock()
}

// Running 返回正在刷新的实例集合副本。
func (s *Scheduler) Running() map[string]bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]bool, len(s.running))
	for k, v := range s.running {
		out[k] = v
	}
	return out
}

// Start 立即刷新全部启用实例，然后周期检查到期实例，直到 ctx 结束。
func (s *Scheduler) Start(ctx context.Context) {
	s.mu.Lock()
	s.ctx = ctx
	s.mu.Unlock()
	s.RefreshNow()
	go func() {
		t := time.NewTicker(TickInterval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				s.tick()
			}
		}
	}()
}

// RefreshNow 立即刷新指定实例；不传则刷新全部启用实例。停用或正在刷新的实例被跳过。
func (s *Scheduler) RefreshNow(ids ...string) {
	s.mu.Lock()
	if len(ids) == 0 {
		ids = append([]string(nil), s.order...)
	}
	started := s.startLocked(ids)
	s.mu.Unlock()
	if started {
		s.notify()
	}
}

func (s *Scheduler) tick() {
	s.mu.Lock()
	now := s.now()
	var due []string
	for _, id := range s.order {
		iv := s.intervals[id]
		if iv > 0 && !s.paused[id] && !now.Before(s.lastAttempt[id].Add(iv)) {
			due = append(due, id)
		}
	}
	started := s.startLocked(due)
	s.mu.Unlock()
	if started {
		s.notify()
	}
}

// startLocked 在持锁状态下启动刷新，返回是否有新刷新开始。
func (s *Scheduler) startLocked(ids []string) bool {
	started := false
	for _, id := range ids {
		inst, ok := s.insts[id]
		if !ok || inst.Disabled || s.running[id] {
			continue
		}
		s.running[id] = true
		s.lastAttempt[id] = s.now()
		started = true
		s.wg.Add(1)
		go s.run(s.ctx, inst)
	}
	return started
}

func (s *Scheduler) run(parent context.Context, inst model.Instance) {
	defer s.wg.Done()
	s.sem <- struct{}{}
	ctx, cancel := context.WithTimeout(parent, s.Timeout)
	s.fetch(ctx, inst)
	cancel()
	<-s.sem
	s.mu.Lock()
	delete(s.running, inst.ID)
	s.mu.Unlock()
	s.notify()
}

func (s *Scheduler) notify() {
	s.mu.Lock()
	ls := append([]func(){}, s.listeners...)
	s.mu.Unlock()
	for _, fn := range ls {
		fn()
	}
}

// Wait 等待所有进行中的刷新结束。
func (s *Scheduler) Wait() { s.wg.Wait() }
