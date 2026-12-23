package api

import (
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"transport-api/internal/auth"
	"transport-api/internal/store"
)

const sessionCookie = "traffic_session"

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// registerAuthRoutes 注册登录/登出/当前用户接口。
func registerAuthRoutes(r *gin.Engine, s *store.Store, mgr *auth.Manager) {
	loginLimiter := newRateLimiter(10, time.Minute)
	r.POST("/api/auth/login",
		rateLimitMiddleware(loginLimiter, keyByClientIP, "登录尝试过于频繁，请稍后再试"),
		func(c *gin.Context) {
		var req loginRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请求体格式错误"})
			return
		}
		req.Username = strings.TrimSpace(req.Username)
		if req.Username == "" || req.Password == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请输入用户名和密码"})
			return
		}

		user, err := s.Authenticate(c, req.Username, req.Password)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		if user == nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "用户名或密码错误"})
			return
		}

		token, expires, err := mgr.Create(user.UserID, user.Username, user.Role)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "创建会话失败"})
			return
		}
		maxAge := int(time.Until(expires).Seconds())
		secure := isSecureRequest(c)
		http.SetCookie(c.Writer, &http.Cookie{
			Name:     sessionCookie,
			Value:    token,
			Path:     "/",
			MaxAge:   maxAge,
			HttpOnly: true,
			Secure:   secure,
			SameSite: http.SameSiteLaxMode,
		})
		c.JSON(http.StatusOK, user)
	})

	r.POST("/api/auth/logout", func(c *gin.Context) {
		if token, err := c.Cookie(sessionCookie); err == nil {
			mgr.Delete(token)
		}
		http.SetCookie(c.Writer, &http.Cookie{
			Name:     sessionCookie,
			Value:    "",
			Path:     "/",
			MaxAge:   -1,
			HttpOnly: true,
			Secure:   isSecureRequest(c),
			SameSite: http.SameSiteLaxMode,
		})
		c.Status(http.StatusNoContent)
	})

	r.GET("/api/auth/me", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"user_id":  c.GetInt("user_id"),
			"username": c.GetString("username"),
			"role":     c.GetString("role"),
		})
	})
}

// authMiddleware 保护除登录和健康检查之外的所有 /api/* 接口。
// 静态页面和 /static 放行,由前端根据 /api/auth/me 的结果决定跳转。
func authMiddleware(mgr *auth.Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if !strings.HasPrefix(path, "/api/") ||
			path == "/api/auth/login" || path == "/api/ping" {
			c.Next()
			return
		}

		token, err := c.Cookie(sessionCookie)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
			return
		}
		sess, ok := mgr.Get(token)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "登录已过期,请重新登录"})
			return
		}

		c.Set("user_id", sess.UserID)
		c.Set("username", sess.Username)
		c.Set("role", sess.Role)
		c.Next()
	}
}

// requireAdmin 写操作与管理类接口仅管理员可用。
func requireAdmin(c *gin.Context) {
	if c.GetString("role") != "admin" {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "需要管理员权限"})
		return
	}
	c.Next()
}

// isSecureRequest 在显式配置 COOKIE_SECURE=true 或 HTTPS（含 Caddy 反代）时启用 Secure Cookie。
func isSecureRequest(c *gin.Context) bool {
	if strings.EqualFold(os.Getenv("COOKIE_SECURE"), "true") {
		return true
	}
	if c.Request != nil && c.Request.TLS != nil {
		return true
	}
	return strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
}
