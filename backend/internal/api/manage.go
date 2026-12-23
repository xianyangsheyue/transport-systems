package api

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"transport-api/internal/store"
)

func registerManageRoutes(r *gin.Engine, s *store.Store) {
	r.GET("/api/regions", requireAdmin, func(c *gin.Context) {
		items, err := s.Regions(c)
		respond(c, items, err)
	})

	// ---------------- 路段 ----------------

	r.GET("/api/segments", requireAdmin, func(c *gin.Context) {
		items, err := s.ListSegmentsAdmin(c)
		respond(c, items, err)
	})

	r.POST("/api/segments", requireAdmin, func(c *gin.Context) {
		var req store.SegmentInput
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请求体格式错误"})
			return
		}
		if msg := validateSegment(&req); msg != "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": msg})
			return
		}
		item, err := s.CreateSegment(c, req)
		if err != nil {
			handleWriteError(c, err, false)
			return
		}
		c.JSON(http.StatusCreated, item)
	})

	r.PUT("/api/segments/:id", requireAdmin, func(c *gin.Context) {
		id, ok := parseID(c)
		if !ok {
			return
		}
		var req store.SegmentInput
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请求体格式错误"})
			return
		}
		if msg := validateSegment(&req); msg != "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": msg})
			return
		}
		item, err := s.UpdateSegment(c, int(id), req)
		if err != nil {
			handleWriteError(c, err, false)
			return
		}
		c.JSON(http.StatusOK, item)
	})

	r.DELETE("/api/segments/:id", requireAdmin, func(c *gin.Context) {
		id, ok := parseID(c)
		if !ok {
			return
		}
		if err := s.DeleteSegment(c, int(id)); err != nil {
			handleWriteError(c, err, true)
			return
		}
		c.Status(http.StatusNoContent)
	})

	// ---------------- 卡口 ----------------

	r.GET("/api/checkpoints", requireAdmin, func(c *gin.Context) {
		items, err := s.ListCheckpointsAdmin(c)
		respond(c, items, err)
	})

	r.POST("/api/checkpoints", requireAdmin, func(c *gin.Context) {
		var req store.CheckpointInput
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请求体格式错误"})
			return
		}
		if msg := validateCheckpoint(&req); msg != "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": msg})
			return
		}
		item, err := s.CreateCheckpoint(c, req)
		if err != nil {
			handleWriteError(c, err, false)
			return
		}
		c.JSON(http.StatusCreated, item)
	})

	r.PUT("/api/checkpoints/:id", requireAdmin, func(c *gin.Context) {
		id, ok := parseID(c)
		if !ok {
			return
		}
		var req store.CheckpointInput
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请求体格式错误"})
			return
		}
		if msg := validateCheckpoint(&req); msg != "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": msg})
			return
		}
		item, err := s.UpdateCheckpoint(c, int(id), req)
		if err != nil {
			handleWriteError(c, err, false)
			return
		}
		c.JSON(http.StatusOK, item)
	})

	r.DELETE("/api/checkpoints/:id", requireAdmin, func(c *gin.Context) {
		id, ok := parseID(c)
		if !ok {
			return
		}
		if err := s.DeleteCheckpoint(c, int(id)); err != nil {
			handleWriteError(c, err, true)
			return
		}
		c.Status(http.StatusNoContent)
	})
}

func validateSegment(req *store.SegmentInput) string {
	req.Name = strings.TrimSpace(req.Name)
	req.StartPoint = strings.TrimSpace(req.StartPoint)
	req.EndPoint = strings.TrimSpace(req.EndPoint)

	if req.RegionID <= 0 {
		return "请选择所属区域"
	}
	if req.Name == "" {
		return "路段名称不能为空"
	}
	if utf8.RuneCountInString(req.Name) > 80 {
		return "路段名称不能超过 80 个字符"
	}
	if req.SpeedLimit < 20 || req.SpeedLimit > 120 {
		return "限速必须在 20~120 km/h 之间"
	}
	if req.LaneCount < 1 || req.LaneCount > 8 {
		return "车道数必须在 1~8 之间"
	}
	if req.LengthM <= 0 {
		return "长度必须大于 0"
	}
	return ""
}

func validateCheckpoint(req *store.CheckpointInput) string {
	req.Name = strings.TrimSpace(req.Name)
	req.Direction = strings.TrimSpace(req.Direction)
	req.InstallDate = strings.TrimSpace(req.InstallDate)

	if req.SegmentID <= 0 {
		return "请选择所属路段"
	}
	if req.Name == "" {
		return "卡口名称不能为空"
	}
	if utf8.RuneCountInString(req.Name) > 80 {
		return "卡口名称不能超过 80 个字符"
	}
	switch req.Direction {
	case "上行", "下行", "双向":
	default:
		return "方向只能是 上行 / 下行 / 双向"
	}
	if req.LaneCount < 1 {
		return "车道数必须大于 0"
	}
	if req.InstallDate != "" {
		if _, err := time.ParseInLocation("2006-01-02", req.InstallDate, shanghai); err != nil {
			return "安装日期格式应为 YYYY-MM-DD"
		}
	}
	return ""
}

// handleWriteError 把数据库错误映射为合适的 HTTP 状态码。
func handleWriteError(c *gin.Context, err error, onDelete bool) {
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if e := pgError(err); e != nil {
		switch e.Code {
		case "23503", "23001": // 外键约束 / RESTRICT 删除限制
			if onDelete {
				c.JSON(http.StatusConflict, gin.H{"error": "该记录被其他数据引用(如卡口、过车记录),无法删除"})
			} else {
				c.JSON(http.StatusBadRequest, gin.H{"error": "关联的区域或路段不存在"})
			}
			return
		case "23505": // 唯一约束 / 部分唯一索引
			if e.ConstraintName == "uq_congestion_single_open" {
				c.JSON(http.StatusConflict, gin.H{"error": "该路段已有未结束的拥堵事件"})
			} else {
				c.JSON(http.StatusConflict, gin.H{"error": "记录已存在，存在唯一性冲突"})
			}
			return
		case "23514": // CHECK / 触发器
			c.JSON(http.StatusBadRequest, gin.H{"error": e.Message})
			return
		case "23502": // NOT NULL
			c.JSON(http.StatusBadRequest, gin.H{"error": "缺少必填字段"})
			return
		}
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
}
