package collector

import (
	"context"
	"math/rand"
	"time"
)

// Mock 在没有 AMAP_KEY 时提供模拟路况,保证整条链路可跑。
type Mock struct{}

func NewMock() *Mock { return &Mock{} }

func (m *Mock) Name() string { return "mock" }

func (m *Mock) Drive(ctx context.Context, origin, dest string) (distanceM, durationS int, err error) {
	distanceM = 1200 + rand.Intn(2800)

	hour := time.Now().In(time.FixedZone("CST", 8*3600)).Hour()
	peak := (hour >= 7 && hour <= 9) || (hour >= 17 && hour <= 19)

	speed := 40 + rand.Float64()*20 // 平峰 40~60 km/h
	if peak {
		speed = 15 + rand.Float64()*18 // 高峰 15~33 km/h
	}

	durationS = int(float64(distanceM) / (speed / 3.6))
	if durationS < 1 {
		durationS = 1
	}
	return distanceM, durationS, nil
}
