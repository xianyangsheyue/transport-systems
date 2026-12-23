package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"transport-api/internal/api"
	"transport-api/internal/collector"
	"transport-api/internal/db"
	"transport-api/internal/store"
)

func main() {
	rootCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	initCtx, cancel := context.WithTimeout(rootCtx, 5*time.Second)
	pool, err := db.New(initCtx)
	if err != nil {
		cancel()
		log.Fatalf("数据库连接失败: %v", err)
	}
	defer pool.Close()
	log.Println("db connected")

	s := store.New(pool)

	nl2sqlPool, err := db.NewNL2SQL(initCtx)
	cancel()
	if err != nil {
		log.Fatalf("NL2SQL 只读数据库连接失败: %v", err)
	}
	if nl2sqlPool != nil {
		defer nl2sqlPool.Close()
		s.SetNL2SQLPool(nl2sqlPool)
		log.Println("nl2sql: 已启用独立只读数据库连接池")
	} else {
		log.Println("nl2sql: 未配置 NL2SQL_DATABASE_URL，将回退主数据库连接池（生产环境请配置最小权限只读账号 traffic_nl2sql）")
	}

	// 实时路况采集:默认开启;COLLECTOR=off 关闭,COLLECTOR=mock 强制模拟
	var wg sync.WaitGroup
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

		c := collector.New(s, provider, geocoder, interval)
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.Run(rootCtx)
		}()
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

	srv := &http.Server{
		Addr:              addr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("listening on %s", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		stop()
		wg.Wait()
		log.Fatalf("HTTP 服务异常退出: %v", err)
	case <-rootCtx.Done():
		log.Println("收到退出信号，开始优雅停机...")
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("HTTP 优雅停机失败: %v", err)
	}
	wg.Wait()
	log.Println("服务已安全退出")
}
