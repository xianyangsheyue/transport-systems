package main

import (
	"context"
	"log"
	"os"
	"strconv"
	"time"

	"transport-api/internal/api"
	"transport-api/internal/collector"
	"transport-api/internal/db"
	"transport-api/internal/store"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := db.New(ctx)
	if err != nil {
		log.Fatalf("数据库连接失败: %v", err)
	}
	defer pool.Close()
	log.Println("db connected")

	s := store.New(pool)

	// 实时路况采集:默认开启;COLLECTOR=off 关闭,COLLECTOR=mock 强制模拟
	collectorCtx, stopCollector := context.WithCancel(context.Background())
	defer stopCollector()

	if mode := os.Getenv("COLLECTOR"); mode != "off" {
		interval := 10 * time.Minute
		if v := os.Getenv("COLLECT_INTERVAL_MINUTES"); v != "" {
			if m, err := strconv.Atoi(v); err == nil && m > 0 {
				interval = time.Duration(m) * time.Minute
			}
		}

		var (
			provider collector.Provider
			geocoder collector.GeoCoder
		)
		if key := os.Getenv("AMAP_KEY"); key != "" && mode != "mock" {
			amap := collector.NewAMap(key)
			provider = amap
			geocoder = amap
			log.Println("collector: 使用高德路径规划推算路况")
		} else {
			provider = collector.NewMock()
			log.Println("collector: 未配置 AMAP_KEY,使用模拟路况数据")
		}

		go collector.New(s, provider, geocoder, interval).Run(collectorCtx)
	}

	r := api.NewRouter(s)

	// LISTEN_ADDR 优先(生产环境用 127.0.0.1:8081 只监听本机);
	// 否则用 PORT,默认 8081。
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		port := os.Getenv("PORT")
		if port == "" {
			port = "8081"
		}
		addr = ":" + port
	}
	log.Printf("listening on %s", addr)
	if err := r.Run(addr); err != nil {
		log.Fatal(err)
	}
}
