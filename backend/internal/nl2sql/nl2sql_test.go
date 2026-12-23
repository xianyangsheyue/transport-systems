package nl2sql

import (
	"strings"
	"testing"
)

func TestExtractSQL(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "plain select with semicolon",
			in:   "  SELECT * FROM v_realtime_latest; \n",
			want: "SELECT * FROM v_realtime_latest",
		},
		{
			name: "fenced sql block",
			in:   "以下是查询：\n```sql\nSELECT segment_name, ratio FROM v_current_congestion LIMIT 5;\n```\n",
			want: "SELECT segment_name, ratio FROM v_current_congestion LIMIT 5",
		},
		{
			name: "fenced block without lang",
			in:   "```\nWITH t AS (SELECT 1) SELECT * FROM t;\n```",
			want: "WITH t AS (SELECT 1) SELECT * FROM t",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ExtractSQL(tc.in); got != tc.want {
				t.Fatalf("ExtractSQL() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestValidateSQL(t *testing.T) {
	allowed := []string{
		"SELECT segment_name, status, speed FROM v_realtime_latest ORDER BY ratio DESC LIMIT 10",
		"WITH top_seg AS (SELECT segment_id, ratio FROM v_current_congestion) SELECT * FROM top_seg LIMIT 5",
		"SELECT COUNT(*) FROM congestion_event WHERE reporter_id IS NOT NULL",
	}
	for _, q := range allowed {
		if err := ValidateSQL(q); err != nil {
			t.Errorf("ValidateSQL(%q) unexpected error: %v", q, err)
		}
	}

	blocked := []struct {
		name string
		sql  string
	}{
		{"empty", ""},
		{"non-select", "SHOW server_version"},
		{"multi-statement", "SELECT 1; SELECT 2"},
		{"insert", "INSERT INTO region(region_name, region_type) VALUES ('x', '区')"},
		{"cte-delete", "WITH d AS (DELETE FROM alert RETURNING *) SELECT * FROM d"},
		{"update", "UPDATE congestion_event SET level = 5"},
		{"line-comment", "SELECT 1 -- bypass"},
		{"block-comment", "SELECT /* comment */ 1"},
		{"sys_user", "SELECT username, password_hash FROM sys_user"},
		{"sys_user-mixed-case", "SELECT * FROM Public.Sys_User LIMIT 10"},
		{"pg_catalog", "SELECT * FROM pg_catalog.pg_tables"},
		{"information_schema", "SELECT table_name FROM information_schema.tables"},
		{"pg_shadow", "SELECT * FROM pg_shadow"},
		{"pg_sleep", "SELECT pg_sleep(5)"},
		{"lo_import", "SELECT lo_import('/etc/passwd')"},
		{"current_setting", "SELECT current_setting('data_directory')"},
		{"explain", "EXPLAIN SELECT 1"},
	}

	for _, tc := range blocked {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateSQL(tc.sql); err == nil {
				t.Fatalf("ValidateSQL(%q) = nil, expected error", tc.sql)
			}
		})
	}
}

func TestBuildMessagesExcludesSysUser(t *testing.T) {
	msgs := BuildMessages("现在哪些路段拥堵？", "2026-12-23")
	if len(msgs) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(msgs))
	}
	sysPrompt := msgs[0].Content
	if !strings.Contains(sysPrompt, "2026-12-23") {
		t.Errorf("expected today date substituted into system prompt")
	}
	if strings.Contains(strings.ToLower(sysPrompt), "sys_user") {
		t.Errorf("system prompt must not expose sys_user table")
	}
	if strings.Contains(strings.ToLower(sysPrompt), "password_hash") {
		t.Errorf("system prompt must not expose password_hash column")
	}
}
