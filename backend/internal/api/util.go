package api

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

var shanghai = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}()

// pageParams 读取 page/size,带默认值和上限保护。
func pageParams(c *gin.Context) (page, size int) {
	page, _ = strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	size, _ = strconv.Atoi(c.DefaultQuery("size", "20"))
	if size < 1 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	return page, size
}

// dateRange 解析 from/to(YYYY-MM-DD),to 按“包含当天”处理,返回 [from, to+1天)。
func dateRange(c *gin.Context) (from, to *time.Time) {
	if s := c.Query("from"); s != "" {
		if t, err := time.ParseInLocation("2006-01-02", s, shanghai); err == nil {
			from = &t
		}
	}
	if s := c.Query("to"); s != "" {
		if t, err := time.ParseInLocation("2006-01-02", s, shanghai); err == nil {
			t = t.AddDate(0, 0, 1)
			to = &t
		}
	}
	return from, to
}

func formatTime(t time.Time) string {
	return t.In(shanghai).Format("2006-01-02 15:04:05")
}
