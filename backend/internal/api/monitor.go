package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"transport-api/internal/store"
)

func registerMonitorRoutes(r *gin.Engine, s *store.Store) {
	// 监测总览:路段状态统计 + 关注/上报/告警 + 今日天气
	r.GET("/api/monitor/summary", func(c *gin.Context) {
		userID := c.GetInt("user_id")

		latest, err := s.LatestSegmentStatus(c)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		severe, congested, slow, smooth := 0, 0, 0, 0
		var latestTS *time.Time
		for _, item := range latest {
			switch item.Status {
			case "严重拥堵":
				severe++
			case "拥堵":
				congested++
			case "缓行":
				slow++
			case "畅通":
				smooth++
			}
			t := item.TS
			if latestTS == nil || t.After(*latestTS) {
				latestTS = &t
			}
		}

		watch, err := s.ListWatch(c, userID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		_, unread, err := s.ListAlerts(c, userID, 1)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		reports, err := s.TodayReportCount(c)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		weather, err := s.TodayWeather(c)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"segments":      len(latest),
			"severe":        severe,
			"congested":     congested,
			"slow":          slow,
			"smooth":        smooth,
			"watched":       len(watch),
			"unread_alerts": unread,
			"today_reports": reports,
			"latest_ts":     latestTS,
			"weather_today": weather,
		})
	})

	// ---------------- 关注路段 ----------------

	r.GET("/api/watch", func(c *gin.Context) {
		items, err := s.ListWatch(c, c.GetInt("user_id"))
		respond(c, items, err)
	})

	r.POST("/api/watch", func(c *gin.Context) {
		var req struct {
			SegmentID int `json:"segment_id"`
		}
		if err := c.ShouldBindJSON(&req); err != nil || req.SegmentID <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请选择路段"})
			return
		}
		if err := s.AddWatch(c, c.GetInt("user_id"), req.SegmentID); err != nil {
			if e := pgError(err); e != nil && e.Code == "23503" {
				c.JSON(http.StatusBadRequest, gin.H{"error": "路段不存在"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, gin.H{"segment_id": req.SegmentID})
	})

	r.DELETE("/api/watch/:segment_id", func(c *gin.Context) {
		segID, err := strconv.Atoi(c.Param("segment_id"))
		if err != nil || segID <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无效的路段 ID"})
			return
		}
		if err := s.RemoveWatch(c, c.GetInt("user_id"), segID); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.Status(http.StatusNoContent)
	})

	// ---------------- 告警 ----------------

	r.GET("/api/alerts", func(c *gin.Context) {
		limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
		if limit < 1 {
			limit = 20
		}
		if limit > 100 {
			limit = 100
		}
		items, unread, err := s.ListAlerts(c, c.GetInt("user_id"), limit)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items, "unread": unread})
	})

	r.POST("/api/alerts/read-all", func(c *gin.Context) {
		if err := s.MarkAllAlertsRead(c, c.GetInt("user_id")); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.Status(http.StatusNoContent)
	})

	r.POST("/api/alerts/:id/read", func(c *gin.Context) {
		id, ok := parseID(c)
		if !ok {
			return
		}
		if err := s.MarkAlertRead(c, c.GetInt("user_id"), id); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.Status(http.StatusNoContent)
	})

	// ---------------- 天气 ----------------

	r.GET("/api/weather/today", func(c *gin.Context) {
		today, err := s.TodayWeather(c)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		recent, err := s.RecentWeather(c, 7)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"today": today, "recent": recent})
	})

	// ---------------- 真实路况历史趋势 ----------------

	r.GET("/api/realtime-trend", func(c *gin.Context) {
		days, _ := strconv.Atoi(c.DefaultQuery("days", "7"))
		if days < 1 {
			days = 7
		}
		if days > 30 {
			days = 30
		}
		items, err := s.RealtimeTrend(c, days)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"days": days, "items": items})
	})

	// ---------------- 最近用户上报 ----------------

	r.GET("/api/reports/recent", func(c *gin.Context) {
		limit, _ := strconv.Atoi(c.DefaultQuery("limit", "8"))
		if limit < 1 {
			limit = 8
		}
		if limit > 50 {
			limit = 50
		}
		items, err := s.RecentReports(c, limit)
		respond(c, items, err)
	})

	// ---------------- 性能压测:分区裁剪（仅管理员） ----------------

	r.GET("/api/benchmark/partition", requireAdmin, func(c *gin.Context) {
		month := strings.TrimSpace(c.DefaultQuery("month", "2026-03"))
		plan, err := s.BenchmarkPartition(c, month)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"month": month, "plan": plan})
	})
}
