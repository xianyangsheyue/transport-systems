package api

import (
	"github.com/gin-gonic/gin"

	"transport-api/internal/store"
)

// NewRouter 注册所有 HTTP 路由。
func NewRouter(s *store.Store) *gin.Engine {
	r := gin.Default()

	registerAnalysisRoutes(r, s)
	registerRealtimeRoutes(r, s)
	registerVehicleRoutes(r, s)
	registerCongestionRoutes(r, s)
	registerManageRoutes(r, s)
	registerNl2SQLRoutes(r, s)
	registerExportRoutes(r, s)

	// 前端静态资源:web/ 目录
	r.Static("/static", "./web")
	r.GET("/", func(c *gin.Context) {
		c.File("./web/index.html")
	})
	r.GET("/vehicles", func(c *gin.Context) {
		c.File("./web/vehicles.html")
	})
	r.GET("/congestion", func(c *gin.Context) {
		c.File("./web/congestion.html")
	})
	r.GET("/manage", func(c *gin.Context) {
		c.File("./web/manage.html")
	})

	return r
}
