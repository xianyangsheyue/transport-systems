package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"transport-api/internal/store"
)

func registerAnalysisRoutes(r *gin.Engine, s *store.Store) {
	r.GET("/api/ping", func(c *gin.Context) {
		now, err := s.Ping(c)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "db_time": now})
	})

	r.GET("/api/hourly-flow", requireAdmin, func(c *gin.Context) {
		items, err := s.HourlyFlow(c)
		respond(c, items, err)
	})

	r.GET("/api/hourly-speed", requireAdmin, func(c *gin.Context) {
		items, err := s.HourlySpeed(c)
		respond(c, items, err)
	})

	r.GET("/api/day-type-comparison", requireAdmin, func(c *gin.Context) {
		items, err := s.DayTypeComparison(c)
		respond(c, items, err)
	})

	r.GET("/api/monthly-trend", requireAdmin, func(c *gin.Context) {
		items, err := s.MonthlyTrend(c)
		respond(c, items, err)
	})

	r.GET("/api/congestion-top", requireAdmin, func(c *gin.Context) {
		items, err := s.CongestionTop(c)
		respond(c, items, err)
	})

	r.GET("/api/congestion-causes", requireAdmin, func(c *gin.Context) {
		items, err := s.CongestionCauses(c)
		respond(c, items, err)
	})

	r.GET("/api/weather-speed", requireAdmin, func(c *gin.Context) {
		items, err := s.WeatherSpeed(c)
		respond(c, items, err)
	})

	r.GET("/api/district-ranking", requireAdmin, func(c *gin.Context) {
		items, err := s.DistrictRanking(c)
		respond(c, items, err)
	})

	r.GET("/api/vehicle-types", requireAdmin, func(c *gin.Context) {
		items, err := s.VehicleTypes(c)
		respond(c, items, err)
	})

	r.GET("/api/checkpoint-top", requireAdmin, func(c *gin.Context) {
		items, err := s.CheckpointTop(c)
		respond(c, items, err)
	})
}

// respond 统一处理"查询结果 + 错误"的返回格式。
func respond[T any](c *gin.Context, items []T, err error) {
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, items)
}
