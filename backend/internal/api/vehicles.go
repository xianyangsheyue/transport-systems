package api

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"transport-api/internal/store"
)

func registerVehicleRoutes(r *gin.Engine, s *store.Store) {
	// 路段下拉列表(拥堵事件表单用)
	r.GET("/api/road-segments", func(c *gin.Context) {
		items, err := s.RoadSegments(c)
		respond(c, items, err)
	})

	// 车辆过车记录(分页 + 可选时间范围，仅管理员)
	r.GET("/api/vehicles/:plate/passes", requireAdmin, func(c *gin.Context) {
		plate := strings.TrimSpace(c.Param("plate"))
		if plate == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请输入车牌号"})
			return
		}

		page, size := pageParams(c)
		from, to := dateRange(c)

		result, err := s.VehiclePasses(c, plate, page, size, from, to)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		if result.Vehicle == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "未找到该车辆"})
			return
		}
		c.JSON(http.StatusOK, result)
	})
}
