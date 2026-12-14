package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"transport-api/internal/store"
)

// NewRouter 注册所有 HTTP 路由。
func NewRouter(s *store.Store) *gin.Engine {
	r := gin.Default()

	r.GET("/api/ping", func(c *gin.Context) {
		now, err := s.Ping(c)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "db_time": now})
	})

	r.GET("/api/hourly-flow", func(c *gin.Context) {
		items, err := s.HourlyFlow(c)
		respond(c, items, err)
	})

	r.GET("/api/hourly-speed", func(c *gin.Context) {
		items, err := s.HourlySpeed(c)
		respond(c, items, err)
	})

	r.GET("/api/day-type-comparison", func(c *gin.Context) {
		items, err := s.DayTypeComparison(c)
		respond(c, items, err)
	})

	r.GET("/api/monthly-trend", func(c *gin.Context) {
		items, err := s.MonthlyTrend(c)
		respond(c, items, err)
	})

	r.GET("/api/congestion-top", func(c *gin.Context) {
		items, err := s.CongestionTop(c)
		respond(c, items, err)
	})

	r.GET("/api/congestion-causes", func(c *gin.Context) {
		items, err := s.CongestionCauses(c)
		respond(c, items, err)
	})

	r.GET("/api/weather-speed", func(c *gin.Context) {
		items, err := s.WeatherSpeed(c)
		respond(c, items, err)
	})

	r.GET("/api/district-ranking", func(c *gin.Context) {
		items, err := s.DistrictRanking(c)
		respond(c, items, err)
	})

	r.GET("/api/vehicle-types", func(c *gin.Context) {
		items, err := s.VehicleTypes(c)
		respond(c, items, err)
	})

	r.GET("/api/checkpoint-top", func(c *gin.Context) {
		items, err := s.CheckpointTop(c)
		respond(c, items, err)
	})

	// 前端静态资源:web/ 目录
	r.Static("/static", "./web")
	r.GET("/", func(c *gin.Context) {
		c.File("./web/index.html")
	})

	return r
}

// respond 统一处理"查询结果 + 错误"的返回格式。
func respond[T any](c *gin.Context, items []T, err error) {
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, items)
}
