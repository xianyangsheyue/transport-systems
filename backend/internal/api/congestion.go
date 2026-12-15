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

	r.POST("/api/congestion-events", requireAdmin, func(c *gin.Context) {
		var req createCongestionRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请求体格式错误"})
			return
		}
		if req.RoadSegmentID <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请选择路段"})
			return
		}
		if req.Level < 1 || req.Level > 5 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "拥堵等级必须在 1~5 之间"})
			return
		}
		if utf8.RuneCountInString(req.Cause) > 100 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "原因不能超过 100 个字符"})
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

		item, err := s.CreateCongestion(c, store.CreateCongestionInput{
			RoadSegmentID: req.RoadSegmentID,
			StartTime:     start,
			Level:         req.Level,
			Cause:         strings.TrimSpace(req.Cause),
		})
		if err != nil {
			if e := pgError(err); e != nil {
				switch e.Code {
				case "23503": // 外键不存在
					c.JSON(http.StatusBadRequest, gin.H{"error": "路段不存在"})
					return
				case "23514": // 触发器/约束校验失败
					c.JSON(http.StatusBadRequest, gin.H{"error": e.Message})
					return
				}
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, item)
	})

	r.PATCH("/api/congestion-events/:id/close", requireAdmin, func(c *gin.Context) {
		id, ok := parseID(c)
		if !ok {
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

	r.DELETE("/api/congestion-events/:id", requireAdmin, func(c *gin.Context) {
		id, ok := parseID(c)
		if !ok {
			return
		}
		err := s.DeleteCongestion(c, id)
		switch {
		case err == nil:
			c.Status(http.StatusNoContent)
		case errors.Is(err, store.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		}
	})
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
