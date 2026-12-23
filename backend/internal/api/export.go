package api

import (
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"transport-api/internal/store"
)

func registerExportRoutes(r *gin.Engine, s *store.Store) {
	// 月度流量（仅管理员）
	r.GET("/api/export/monthly-trend.csv", requireAdmin, func(c *gin.Context) {
		items, err := s.MonthlyTrend(c)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		rows := make([][]string, 0, len(items))
		for _, item := range items {
			rows = append(rows, []string{item.Month, strconv.FormatInt(item.PassCount, 10)})
		}
		writeCSV(c, "monthly-trend.csv", []string{"月份", "过车量"}, rows)
	})

	// 拥堵事件（仅管理员）
	r.GET("/api/export/congestion-events.csv", requireAdmin, func(c *gin.Context) {
		items, _, err := s.ListCongestion(c, "", 0, 1, 100000)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		rows := make([][]string, 0, len(items))
		for _, item := range items {
			end := ""
			if item.EndTime != nil {
				end = formatTime(*item.EndTime)
			}
			status := "进行中"
			if item.EndTime != nil {
				status = "已结束"
			}
			rows = append(rows, []string{
				item.RoadSegmentName,
				formatTime(item.StartTime),
				end,
				strconv.Itoa(item.Level),
				item.Cause,
				status,
			})
		}
		writeCSV(c, "congestion-events.csv",
			[]string{"路段", "开始时间", "结束时间", "等级", "原因", "状态"}, rows)
	})

	// 某辆车的过车记录（仅管理员）
	r.GET("/api/export/pass-records.csv", requireAdmin, func(c *gin.Context) {
		plate := strings.TrimSpace(c.Query("plate"))
		if plate == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请提供 plate 参数"})
			return
		}

		limit, _ := strconv.Atoi(c.DefaultQuery("limit", "10000"))
		if limit < 1 {
			limit = 10000
		}
		if limit > 50000 {
			limit = 50000
		}

		from, to := dateRange(c)
		result, err := s.VehiclePasses(c, plate, 1, limit, from, to)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		if result.Vehicle == nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "未找到该车辆"})
			return
		}

		rows := make([][]string, 0, len(result.Items))
		for _, item := range result.Items {
			rows = append(rows, []string{
				formatTime(item.PassTime),
				item.CheckpointName,
				item.RoadSegmentName,
				strconv.FormatFloat(item.Speed, 'f', 1, 64),
				strconv.Itoa(item.LaneNo),
			})
		}
		writeCSV(c, "pass-records.csv",
			[]string{"过车时间", "卡口", "路段", "车速 (km/h)", "车道"}, rows)
	})
}

// sanitizeCSVCell 防止表格软件把用户输入的公式字符当作公式执行。
func sanitizeCSVCell(cell string) string {
	if cell == "" {
		return cell
	}
	switch cell[0] {
	case '=', '+', '@', '\t', '\r':
		return "'" + cell
	case '-':
		if _, err := strconv.ParseFloat(cell, 64); err != nil {
			return "'" + cell
		}
	}
	return cell
}

// writeCSV 输出带 UTF-8 BOM 的 CSV,保证 Excel 打开中文不乱码。
func writeCSV(c *gin.Context, filename string, header []string, rows [][]string) {
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="`+filename+`"`)
	if _, err := c.Writer.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return
	}
	w := csv.NewWriter(c.Writer)
	_ = w.Write(header)
	for _, row := range rows {
		safe := make([]string, len(row))
		for i, cell := range row {
			safe[i] = sanitizeCSVCell(cell)
		}
		_ = w.Write(safe)
	}
	w.Flush()
}
