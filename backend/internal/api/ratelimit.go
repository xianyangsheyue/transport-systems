package api

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type rateBucket struct {
	count   int
	resetAt time.Time
}

// rateLimiter 提供轻量级固定时间窗口限流器（按 key 隔离，自动清理过期记录）。
type rateLimiter struct {
	mu          sync.Mutex
	limit       int
	window      time.Duration
	nowFn       func() time.Time
	buckets     map[string]*rateBucket
	lastCleanup time.Time
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{
		limit:       limit,
		window:      window,
		nowFn:       time.Now,
		buckets:     make(map[string]*rateBucket),
		lastCleanup: time.Now(),
	}
}

func (l *rateLimiter) Allow(key string) bool {
	now := l.nowFn()

	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.lastCleanup) >= l.window {
		for k, b := range l.buckets {
			if !now.Before(b.resetAt) {
				delete(l.buckets, k)
			}
		}
		l.lastCleanup = now
	}

	b, ok := l.buckets[key]
	if !ok || !now.Before(b.resetAt) {
		l.buckets[key] = &rateBucket{
			count:   1,
			resetAt: now.Add(l.window),
		}
		return true
	}
	if b.count >= l.limit {
		return false
	}
	b.count++
	return true
}

func rateLimitMiddleware(limiter *rateLimiter, keyFn func(*gin.Context) string, message string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !limiter.Allow(keyFn(c)) {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": message})
			return
		}
		c.Next()
	}
}

func keyByClientIP(c *gin.Context) string {
	return "ip:" + c.ClientIP()
}

func keyByUserOrIP(c *gin.Context) string {
	if uid := c.GetInt("user_id"); uid > 0 {
		return "uid:" + strconv.Itoa(uid)
	}
	return keyByClientIP(c)
}
