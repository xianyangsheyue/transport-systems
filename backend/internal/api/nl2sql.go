package api

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"transport-api/internal/nl2sql"
	"transport-api/internal/store"
)

type nl2sqlRequest struct {
	Question string `json:"question"`
}

func registerNl2SQLRoutes(r *gin.Engine, s *store.Store) {
	cfg := nl2sql.ConfigFromEnv()
	nl2sqlLimiter := newRateLimiter(10, time.Minute)

	r.POST("/api/nl2sql",
		rateLimitMiddleware(nl2sqlLimiter, keyByUserOrIP, "智能查询过于频繁，请稍后再试"),
		func(c *gin.Context) {
		if cfg.APIKey == "" {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "服务端未配置大模型 Key(LLM_API_KEY)"})
			return
		}

		var req nl2sqlRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请求体格式错误"})
			return
		}
		req.Question = strings.TrimSpace(req.Question)
		if req.Question == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请输入问题"})
			return
		}
		if utf8.RuneCountInString(req.Question) > 300 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "问题太长(最多 300 字)"})
			return
		}

		ctx, cancel := context.WithTimeout(c.Request.Context(), 60*time.Second)
		defer cancel()

		today := time.Now().In(shanghai).Format("2006-01-02")
		messages := nl2sql.BuildMessages(req.Question, today)

		var (
			lastErr error
			lastSQL string
		)
		// 最多 2 次尝试:第一次生成;失败时把错误回传给模型修正一次。
		for attempt := 0; attempt < 2; attempt++ {
			content, err := nl2sql.CallLLM(ctx, cfg, messages)
			if err != nil {
				c.JSON(http.StatusBadGateway, gin.H{"error": "调用大模型失败: " + err.Error()})
				return
			}

			lastSQL = nl2sql.ExtractSQL(content)

			if err := nl2sql.ValidateSQL(lastSQL); err != nil {
				lastErr = err
				messages = append(messages,
					nl2sql.Message{Role: "assistant", Content: content},
					nl2sql.Message{Role: "user", Content: "上面的 SQL 不符合要求: " + err.Error() + "。请只返回一条合法的 SELECT 语句。"},
				)
				continue
			}

			columns, rows, err := s.RunReadOnlyQuery(ctx, lastSQL)
			if err != nil {
				lastErr = err
				messages = append(messages,
					nl2sql.Message{Role: "assistant", Content: content},
					nl2sql.Message{Role: "user", Content: "执行 SQL 报错: " + err.Error() + "。请修正后只返回一条 SELECT 语句。"},
				)
				continue
			}

			c.JSON(http.StatusOK, gin.H{
				"question":  req.Question,
				"sql":       lastSQL,
				"columns":   columns,
				"rows":      rows,
				"row_count": len(rows),
			})
			return
		}

		c.JSON(http.StatusUnprocessableEntity, gin.H{
			"error": "未能生成可执行的 SQL: " + lastErr.Error(),
			"sql":   lastSQL,
		})
	})
}
