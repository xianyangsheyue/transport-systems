package collector

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestClassify(t *testing.T) {
	tests := []struct {
		ratio float64
		want  string
	}{
		{0.80, "畅通"},
		{1.19, "畅通"},
		{1.20, "缓行"},
		{1.49, "缓行"},
		{1.50, "拥堵"},
		{1.99, "拥堵"},
		{2.00, "严重拥堵"},
		{3.50, "严重拥堵"},
	}

	for _, tc := range tests {
		if got := classify(tc.ratio); got != tc.want {
			t.Errorf("classify(%.2f) = %q, want %q", tc.ratio, got, tc.want)
		}
	}
}

func TestRoundingHelpers(t *testing.T) {
	if got := round1(34.56); got != 34.6 {
		t.Fatalf("round1(34.56) = %v, want 34.6", got)
	}
	if got := round2(1.236); got != 1.24 {
		t.Fatalf("round2(1.236) = %v, want 1.24", got)
	}
}

func TestMockProviderDrive(t *testing.T) {
	m := NewMock()
	if m.Name() != "mock" {
		t.Fatalf("Name() = %q, want mock", m.Name())
	}
	for i := 0; i < 20; i++ {
		dist, dur, err := m.Drive(context.Background(), "0,0", "0,0")
		if err != nil {
			t.Fatalf("Drive() error: %v", err)
		}
		if dist < 1200 || dist >= 4000 {
			t.Fatalf("unexpected distance %d", dist)
		}
		if dur < 1 {
			t.Fatalf("unexpected duration %d", dur)
		}
	}
}

type flakyQPSProvider struct {
	calls     int
	failTimes int
	failErr   error
}

func (f *flakyQPSProvider) Name() string { return "amap_driving" }

func (f *flakyQPSProvider) Drive(ctx context.Context, origin, dest string) (int, int, error) {
	f.calls++
	if f.calls <= f.failTimes {
		return 0, 0, f.failErr
	}
	return 2400, 300, nil
}

func TestDriveWithRetryOnQPS(t *testing.T) {
	p := &flakyQPSProvider{
		failTimes: 2,
		failErr:   errors.New("高德返回 CUQPS_HAS_EXCEEDED_THE_LIMIT (10021)"),
	}
	dist, dur, err := driveWithRetry(context.Background(), p, "0,0", "1,1", time.Millisecond)
	if err != nil {
		t.Fatalf("expected retry to succeed, got err=%v", err)
	}
	if dist != 2400 || dur != 300 || p.calls != 3 {
		t.Fatalf("unexpected result dist=%d dur=%d calls=%d", dist, dur, p.calls)
	}

	// 非 QPS 错误不应重试
	p2 := &flakyQPSProvider{
		failTimes: 2,
		failErr:   errors.New("高德返回 INVALID_USER_KEY (10001)"),
	}
	if _, _, err := driveWithRetry(context.Background(), p2, "0,0", "1,1", time.Millisecond); err == nil {
		t.Fatalf("expected non-QPS error to fail immediately")
	}
	if p2.calls != 1 {
		t.Fatalf("non-QPS error should not retry, calls=%d", p2.calls)
	}
}
