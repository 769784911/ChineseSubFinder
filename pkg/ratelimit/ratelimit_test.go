package ratelimit

import (
	"context"
	"testing"
	"time"
)

func TestWaitEnforcesInterval(t *testing.T) {
	Reset()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	start := time.Now()
	// 连续 4 次、间隔 50ms：第一次立即通过，之后三次各等 50ms
	for i := 0; i < 4; i++ {
		if err := Wait(ctx, "example.com", 50*time.Millisecond); err != nil {
			t.Fatal(err)
		}
	}
	elapsed := time.Since(start)
	if elapsed < 150*time.Millisecond {
		t.Fatalf("4 calls with 50ms interval should take >= 150ms, got %v", elapsed)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("waited too long: %v", elapsed)
	}
}

func TestWaitZeroIntervalIsNoop(t *testing.T) {
	Reset()
	ctx := context.Background()
	start := time.Now()
	for i := 0; i < 100; i++ {
		if err := Wait(ctx, "example.com", 0); err != nil {
			t.Fatal(err)
		}
	}
	if d := time.Since(start); d > 200*time.Millisecond {
		t.Fatalf("interval 0 must not block, took %v", d)
	}
}

func TestWaitRespectsContext(t *testing.T) {
	Reset()
	// 先占住一个很长的间隔
	if err := Wait(context.Background(), "slow.com", 10*time.Second); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := Wait(ctx, "slow.com", 10*time.Second)
	if err == nil {
		t.Fatal("expected context deadline error")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("should give up when ctx is done, took %v", d)
	}
}

func TestHost(t *testing.T) {
	cases := map[string]string{
		"https://api-shoulei-ssl.xunlei.com/oracle/subtitle?name=x": "api-shoulei-ssl.xunlei.com",
		"http://sub.xmp.sandai.net:8000/subxl/abc.json":             "sub.xmp.sandai.net:8000",
		"not-a-url": "",
	}
	for in, want := range cases {
		if got := Host(in); got != want {
			t.Errorf("Host(%q) = %q, want %q", in, got, want)
		}
	}
}
