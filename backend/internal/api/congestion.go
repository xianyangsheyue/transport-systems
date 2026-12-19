package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"

	"transport-api/internal/store"
)

type createCongestionRequest struct {
	RoadSegmentID int    `json:"road_segment_id"`
	StartTime     string `json:"start_time"` // 可选,RFC3339 或 2006-01-02 15:04:05
	Level         int    `json:"level"`
	Cause         string `json:"cause"`
	Description   string `json:"description"`
}

type updateCongestionRequest struct {
	RoadSegmentID int    `json:"road_segment_id"`
	Level         int    `json:"level"`
	Cause         string `json:"cause"`
	Description   string `json:"description"`
}

func registerCongestionRoutes(r *gin.Engine, s *store.Store) {
	r.GET("/api/congestion-events", func(c *gin.Context) {
		status := c.Query("status")
		if status != "open" && status != "closed" {
			status = ""
		}
		level, _ := strconv.Atoi(c.DefaultQuery("level", "0"))
		if level < 0 || level > 5 {
			level = 0
		}
		page, size := pageParams(c)

		items, total, err := s.ListCongestion(c, status, level, page, size)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"items": items,
			"total": total,
			"page":  page,
			"size":  size,
		})
	})

	// 用户上报:所有登录用户都可以提交
	r.POST("/api/congestion-events", func(c *gin.Context) {
		var req createCongestionRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请求体格式错误"})
			return
		}
		if msg := validateEvent(req.RoadSegmentID, req.Level, req.Cause, req.Description); msg != "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": msg})
			return
		}

		var start *time.Time
		if req.StartTime != "" {
			t, err := parseDateTime(req.StartTime)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "开始时间格式错误"})
				return
			}
			start = &t
		}

		reporterID := c.GetInt("user_id")
		item, err := s.CreateCongestion(c, store.CreateCongestionInput{
			RoadSegmentID: req.RoadSegmentID,
			StartTime:     start,
			Level:         req.Level,
			Cause:         strings.TrimSpace(req.Cause),
			Description:   strings.TrimSpace(req.Description),
			ReporterID:    &reporterID,
		})
		if err != nil {
			handleWriteError(c, err, false)
			return
		}

		// 给关注该路段的用户发告警
		alertType := "拥堵上报"
		if item.Cause == "交通事故" {
			alertType = "事故上报"
		}
		detail := item.Cause
		if detail == "" {
			detail = "用户上报"
		}
		_ = s.AddAlertsForSegment(c, item.RoadSegmentID, alertType, item.Level,
			detail+"（等级 "+strconv.Itoa(item.Level)+"）", &item.EventID)

		c.JSON(http.StatusCreated, item)
	})

	// 修改事件:管理员或上报人本人
	r.PUT("/api/congestion-events/:id", func(c *gin.Context) {
		id, ok := parseID(c)
		if !ok {
			return
		}
		event, err := s.GetCongestion(c, id)
		if err != nil {
			handleWriteError(c, err, false)
			return
		}
		if !canManageEvent(c, event) {
			c.JSON(http.StatusForbidden, gin.H{"error": "只能修改自己上报的事件"})
			return
		}

		var req updateCongestionRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请求体格式错误"})
			return
		}
		if msg := validateEvent(req.RoadSegmentID, req.Level, req.Cause, req.Description); msg != "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": msg})
			return
		}

		item, err := s.UpdateCongestion(c, id, store.UpdateCongestionInput{
			RoadSegmentID: req.RoadSegmentID,
			Level:         req.Level,
			Cause:         strings.TrimSpace(req.Cause),
			Description:   strings.TrimSpace(req.Description),
		})
		if err != nil {
			handleWriteError(c, err, false)
			return
		}
		c.JSON(http.StatusOK, item)
	})

	// 结束事件:管理员或上报人本人
	r.PATCH("/api/congestion-events/:id/close", func(c *gin.Context) {
		id, ok := parseID(c)
		if !ok {
			return
		}
		event, err := s.GetCongestion(c, id)
		if err != nil {
			handleWriteError(c, err, false)
			return
		}
		if !canManageEvent(c, event) {
			c.JSON(http.StatusForbidden, gin.H{"error": "只能结束自己上报的事件"})
			return
		}

		item, err := s.CloseCongestion(c, id)
		switch {
		case err == nil:
			c.JSON(http.StatusOK, item)
		case errors.Is(err, store.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		case errors.Is(err, store.ErrAlreadyClosed):
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
	})

	// 删除事件:管理员或上报人本人
	r.DELETE("/api/congestion-events/:id", func(c *gin.Context) {
		id, ok := parseID(c)
		if !ok {
			return
		}
		event, err := s.GetCongestion(c, id)
		if err != nil {
			handleWriteError(c, err, true)
			return
		}
		if !canManageEvent(c, event) {
			c.JSON(http.StatusForbidden, gin.H{"error": "只能删除自己上报的事件"})
			return
		}

		if err := s.DeleteCongestion(c, id); err != nil {
			handleWriteError(c, err, true)
			return
		}
		c.Status(http.StatusNoContent)
	})
}

func validateEvent(segmentID, level int, cause, description string) string {
	if segmentID <= 0 {
		return "请选择路段"
	}
	if level < 1 || level > 5 {
		return "拥堵等级必须在 1~5 之间"
	}
	if utf8.RuneCountInString(cause) > 100 {
		return "原因不能超过 100 个字符"
	}
	if utf8.RuneCountInString(description) > 200 {
		return "描述不能超过 200 个字符"
	}
	return ""
}

// canManageEvent 管理员可以管理所有事件;普通用户只能管理自己上报的事件。
func canManageEvent(c *gin.Context, event *store.CongestionEvent) bool {
	if c.GetString("role") == "admin" {
		return true
	}
	uid := c.GetInt("user_id")
	return event.ReporterID != nil && *event.ReporterID == uid
}

func parseID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的 ID"})
		return 0, false
	}
	return id, true
}

func parseDateTime(value string) (time.Time, error) {
	if t, err := time.ParseInLocation(time.RFC3339, value, shanghai); err == nil {
		return t, nil
	}
	return time.ParseInLocation("2006-01-02 15:04:05", value, shanghai)
}

func pgError(err error) *pgconn.PgError {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr
	}
	return nil
}
