// Package ratelimit 按「域名」做最小请求间隔的节流。
//
// 目的很朴素：字幕站的接口没有配额文档，但被限流/封 IP 的代价很高。全库扫描时
// 6 个并发线程会同时打同一家站点，几秒钟就是几十个请求，很容易触发风控。
//
// 这里只做最轻的一件事：同一个域名两次请求之间至少间隔 interval。按调用顺序排队，
// 并发安全。interval <= 0 表示不限制。
package ratelimit

import (
	"context"
	"net/url"
	"sync"
	"time"

	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/settings"
)

type slot struct {
	next time.Time // 下一次允许发起请求的时间
}

var (
	mu    sync.Mutex
	slots = map[string]*slot{}
)

// Wait 阻塞到可以发起下一次请求为止。key 一般是域名（同域名共享节奏）。
// ctx 用于取消等待，避免关服务时卡住。
func Wait(ctx context.Context, key string, interval time.Duration) error {
	if interval <= 0 || key == "" {
		return nil
	}

	mu.Lock()
	s := slots[key]
	if s == nil {
		s = &slot{}
		slots[key] = s
	}
	now := time.Now()
	if s.next.Before(now) {
		s.next = now
	}
	wait := s.next.Sub(now)
	// 先占住下一个时间片，后面的调用自然会排在这之后
	s.next = s.next.Add(interval)
	mu.Unlock()

	if wait <= 0 {
		return nil
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// WaitSupplier 按站点配置的最小间隔节流。间隔读 settings（0/缺省用站点默认值，负数不限制），
// 被取消时最多等 60 秒，避免关服务或者扫描取消时卡住。
func WaitSupplier(site, requestURL string) {
	interval := settings.Get().AdvancedSettings.SuppliersSettings.IntervalFor(site)
	if interval <= 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	_ = Wait(ctx, Host(requestURL), interval)
}

// Host 从 URL 里取域名，用作节流的 key。解析失败时返回空串（等于不限制）。
func Host(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return u.Host
}

// Reset 清空节流状态，测试用。
func Reset() {
	mu.Lock()
	defer mu.Unlock()
	slots = map[string]*slot{}
}
