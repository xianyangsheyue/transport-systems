package collector

import (
	"context"
	"testing"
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
