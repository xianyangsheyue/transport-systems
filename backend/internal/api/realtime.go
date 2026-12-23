package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"transport-api/internal/store"
)

func registerRealtimeRoutes(r *gin.Engine, s *store.Store) {
	// 每个路段最新一条实时路况
	r.GET("/api/realtime-status", func(c *gin.Context) {
		items, err := s.LatestSegmentStatus(c)
		respond(c, items, err)
	})

	// 近 N 天按小时聚合的采集速度（供压测页使用，仅管理员）
	r.GET("/api/realtime-hourly", requireAdmin, func(c *gin.Context) {
		days, _ := strconv.Atoi(c.DefaultQuery("days", "7"))
		if days < 1 {
			days = 7
		}
		if days > 30 {
			days = 30
		}

		result, err := s.RealtimeHourlySpeed(c, days)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, result)
	})
}
