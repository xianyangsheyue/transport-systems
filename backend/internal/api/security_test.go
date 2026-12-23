package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"

	"transport-api/internal/auth"
	"transport-api/internal/store"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func TestAuthAndAdminRBAC(t *testing.T) {
	mgr := auth.NewManager(time.Hour)
	r := newRouterWithManager(store.New(nil), mgr)

	analystToken, _, err := mgr.Create(2, "analyst", "analyst")
	if err != nil {
		t.Fatalf("create analyst session: %v", err)
	}
	adminToken, _, err := mgr.Create(1, "admin", "admin")
	if err != nil {
		t.Fatalf("create admin session: %v", err)
	}

	// 1. 未登录访问受保护接口一律 401
	unauthPaths := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/auth/me"},
		{http.MethodGet, "/api/monitor/summary"},
		{http.MethodGet, "/api/benchmark/partition?month=2026-03"},
		{http.MethodPost, "/api/nl2sql"},
	}
	for _, tc := range unauthPaths {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("unauth %s %s => %d, want 401", tc.method, tc.path, rec.Code)
		}
	}

	// 2. 普通用户可正常拿到 /api/auth/me
	req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: analystToken})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("analyst /api/auth/me => %d, want 200", rec.Code)
	}

	// 3. 普通用户访问管理类/压测类/车辆查询/导出类 API 必须 403
	adminOnly := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/benchmark/partition?month=2026-03"},
		{http.MethodGet, "/api/hourly-flow"},
		{http.MethodGet, "/api/hourly-speed"},
		{http.MethodGet, "/api/day-type-comparison"},
		{http.MethodGet, "/api/monthly-trend"},
		{http.MethodGet, "/api/congestion-top"},
		{http.MethodGet, "/api/congestion-causes"},
		{http.MethodGet, "/api/weather-speed"},
		{http.MethodGet, "/api/district-ranking"},
		{http.MethodGet, "/api/vehicle-types"},
		{http.MethodGet, "/api/checkpoint-top"},
		{http.MethodGet, "/api/realtime-hourly?days=7"},
		{http.MethodGet, "/api/vehicles/%E9%BB%91A00001/passes"},
		{http.MethodGet, "/api/regions"},
		{http.MethodGet, "/api/segments"},
		{http.MethodPost, "/api/segments"},
		{http.MethodGet, "/api/checkpoints"},
		{http.MethodPost, "/api/checkpoints"},
		{http.MethodGet, "/api/export/monthly-trend.csv"},
		{http.MethodGet, "/api/export/congestion-events.csv"},
		{http.MethodGet, "/api/export/pass-records.csv?plate=A"},
	}
	for _, tc := range adminOnly {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: analystToken})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("analyst %s %s => %d, want 403", tc.method, tc.path, rec.Code)
		}
	}

	// 4. 管理员通过鉴权进入参数校验（不触发 403）
	adminReq := httptest.NewRequest(http.MethodPost, "/api/segments", strings.NewReader(`{}`))
	adminReq.Header.Set("Content-Type", "application/json")
	adminReq.AddCookie(&http.Cookie{Name: sessionCookie, Value: adminToken})
	adminRec := httptest.NewRecorder()
	r.ServeHTTP(adminRec, adminReq)
	if adminRec.Code != http.StatusBadRequest {
		t.Errorf("admin invalid POST /api/segments => %d, want 400", adminRec.Code)
	}
}

func TestCanManageEvent(t *testing.T) {
	owner := 2
	other := 3

	makeCtx := func(uid int, role string) *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Set("user_id", uid)
		c.Set("role", role)
		return c
	}

	if !canManageEvent(makeCtx(1, "admin"), &store.CongestionEvent{ReporterID: nil}) {
		t.Errorf("admin should manage system/seed events")
	}
	if !canManageEvent(makeCtx(1, "admin"), &store.CongestionEvent{ReporterID: &other}) {
		t.Errorf("admin should manage other users' events")
	}
	if !canManageEvent(makeCtx(2, "analyst"), &store.CongestionEvent{ReporterID: &owner}) {
		t.Errorf("reporter should manage own event")
	}
	if canManageEvent(makeCtx(2, "analyst"), &store.CongestionEvent{ReporterID: &other}) {
		t.Errorf("user must not manage other user's event")
	}
	if canManageEvent(makeCtx(2, "analyst"), &store.CongestionEvent{ReporterID: nil}) {
		t.Errorf("user must not manage system/seed event")
	}
}

func TestRateLimiter(t *testing.T) {
	now := time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC)
	l := newRateLimiter(2, time.Minute)
	l.nowFn = func() time.Time { return now }

	if !l.Allow("u1") || !l.Allow("u1") {
		t.Fatalf("first 2 requests should be allowed")
	}
	if l.Allow("u1") {
		t.Fatalf("3rd request in same window should be blocked")
	}
	// 不同 key 互不影响
	if !l.Allow("u2") {
		t.Fatalf("independent key should be allowed")
	}

	// 时间窗口过后恢复
	now = now.Add(time.Minute + time.Second)
	if !l.Allow("u1") {
		t.Fatalf("request after window reset should be allowed")
	}
}

func TestLoginRateLimitMiddleware(t *testing.T) {
	mgr := auth.NewManager(time.Hour)
	r := newRouterWithManager(store.New(nil), mgr)

	// 前 10 次带空 body 走到参数校验(400)，第 11 次触发 429
	for i := 1; i <= 11; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "198.51.100.10:12345"
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		want := http.StatusBadRequest
		if i == 11 {
			want = http.StatusTooManyRequests
		}
		if rec.Code != want {
			t.Fatalf("attempt %d: got %d, want %d", i, rec.Code, want)
		}
	}
}

func TestHandleWriteErrorMapping(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		onDelete bool
		wantCode int
	}{
		{"not found", store.ErrNotFound, false, http.StatusNotFound},
		{"single open unique violation", &pgconn.PgError{Code: "23505", ConstraintName: "uq_congestion_single_open"}, false, http.StatusConflict},
		{"generic unique violation", &pgconn.PgError{Code: "23505", ConstraintName: "other_uq"}, false, http.StatusConflict},
		{"check violation", &pgconn.PgError{Code: "23514", Message: "车道数超限"}, false, http.StatusBadRequest},
		{"fk on delete", &pgconn.PgError{Code: "23503"}, true, http.StatusConflict},
		{"fk on insert", &pgconn.PgError{Code: "23503"}, false, http.StatusBadRequest},
		{"internal", errors.New("boom"), false, http.StatusInternalServerError},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			handleWriteError(c, tc.err, tc.onDelete)
			if rec.Code != tc.wantCode {
				t.Errorf("got HTTP %d, want %d (body=%s)", rec.Code, tc.wantCode, rec.Body.String())
			}
		})
	}
}

func TestSanitizeCSVCell(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"交通事故", "交通事故"},
		{"-12.5", "-12.5"},
		{"=CMD|' /C calc'!A0", "'=CMD|' /C calc'!A0"},
		{"+SUM(A1:A2)", "'+SUM(A1:A2)"},
		{"@SUM(1,2)", "'@SUM(1,2)"},
		{"-abc", "'-abc"},
		{"", ""},
	}
	for _, tc := range tests {
		if got := sanitizeCSVCell(tc.in); got != tc.want {
			t.Errorf("sanitizeCSVCell(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
