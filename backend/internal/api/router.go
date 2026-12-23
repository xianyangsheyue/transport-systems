package api

import (
	"time"

	"github.com/gin-gonic/gin"

	"transport-api/internal/auth"
	"transport-api/internal/store"
)

// NewRouter 注册所有 HTTP 路由。
func NewRouter(s *store.Store) *gin.Engine {
	// 会话管理:登录后 12 小时有效,保存在内存中(重启后需重新登录)
	return newRouterWithManager(s, auth.NewManager(12*time.Hour))
}

func newRouterWithManager(s *store.Store, mgr *auth.Manager) *gin.Engine {
	r := gin.Default()
	_ = r.SetTrustedProxies([]string{"127.0.0.1", "::1"})

	r.Use(authMiddleware(mgr))

	registerAuthRoutes(r, s, mgr)
	registerAnalysisRoutes(r, s)
	registerRealtimeRoutes(r, s)
	registerVehicleRoutes(r, s)
	registerCongestionRoutes(r, s)
	registerManageRoutes(r, s)
	registerMonitorRoutes(r, s)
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
	r.GET("/login", func(c *gin.Context) {
		c.File("./web/login.html")
	})
	r.GET("/benchmark", func(c *gin.Context) {
		c.File("./web/benchmark.html")
	})

	return r
}
