package analyzer

import (
	"database/sql"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	fieldRE = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_.-]*)=("(?:\\.|[^"])*"|[^\s}]+)`)
	eventRE = regexp.MustCompile(`(?:unhandled responses event: |event=)([A-Za-z0-9_.-]+)`)
)

type logRow struct {
	At     time.Time
	Target string
	Body   string
}

func (s *Store) loadLogs(threadID string) ([]logRow, error) {
	rows, err := s.logsDB.Query(`
		SELECT ts, ts_nanos, target, COALESCE(feedback_log_body,'')
		FROM logs WHERE thread_id = ? ORDER BY ts, ts_nanos`, threadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []logRow
	for rows.Next() {
		var sec, nanos int64
		var r logRow
		if err := rows.Scan(&sec, &nanos, &r.Target, &r.Body); err != nil {
			return nil, err
		}
		r.At = time.Unix(sec, nanos)
		out = append(out, r)
	}
	return out, rows.Err()
}

func parseFields(body string) map[string]string {
	out := map[string]string{}
	for _, m := range fieldRE.FindAllStringSubmatch(body, -1) {
		v := strings.Trim(m[2], `"`)
		out[m[1]] = v
	}
	return out
}

func intField(f map[string]string, key string) int64 {
	v, _ := strconv.ParseInt(f[key], 10, 64)
	return v
}

func boolField(f map[string]string, key string) bool {
	v, _ := strconv.ParseBool(f[key])
	return v
}

func applyLogs(r *rolloutData, rows []logRow) ([]MCPServerStat, []string) {
	mcp := map[string]*MCPServerStat{}
	var warnings []string
	for _, row := range rows {
		f := parseFields(row.Body)
		switch row.Target {
		case "codex_core::tools::parallel":
			if !strings.Contains(row.Body, "tool call completed") {
				continue
			}
			callID := f["call_id"]
			t := r.Tools[callID]
			if t == nil {
				t = &ToolCall{CallID: callID, TurnID: f["turn_id"], Name: f["tool_name"], FinishedAt: row.At}
				r.Tools[callID] = t
			}
			t.Name = firstNonEmpty(f["tool_name"], t.Name)
			t.Source = f["tool_source"]
			t.DispatchDuration = time.Duration(intField(f, "dispatch_duration_ms")) * time.Millisecond
			t.HandlerDuration = time.Duration(intField(f, "handler_duration_ms")) * time.Millisecond
			t.Duration = time.Duration(intField(f, "total_duration_ms")) * time.Millisecond
			t.FinishedAt = row.At
			if t.StartedAt.IsZero() && t.Duration > 0 {
				t.StartedAt = row.At.Add(-t.Duration)
			}
			t.Success = f["execution_started"] != "false"
			t.MCPServer = f["server_name"]
			if t.MCPServer != "" {
				st := getMCP(mcp, t.MCPServer)
				st.Calls++
				st.CallTime += t.Duration
			}
		case "codex_mcp::connection_manager":
			name := f["server_name"]
			if name == "" {
				continue
			}
			st := getMCP(mcp, name)
			if v := int(intField(f, "tool_count")); v > st.ToolCount {
				st.ToolCount = v
			}
			st.Cached = st.Cached || boolField(f, "has_cached_tools")
			st.StartupComplete = st.StartupComplete || boolField(f, "startup_complete")
		case "codex_core::responses_retry":
			warnings = append(warnings, "model stream disconnected and retried")
		case "codex_core_skills::render":
			if strings.Contains(row.Body, "truncated skill metadata") {
				warnings = append(warnings, "skill descriptions were truncated to fit the skills context budget")
			}
		}
		if row.Target == "codex_api::sse::responses" {
			if m := eventRE.FindStringSubmatch(row.Body); len(m) == 2 {
				kind := "model"
				name := m[1]
				if name == "response.content_part.added" {
					kind = "output"
				}
				r.Timeline = append(r.Timeline, TimelineEvent{At: row.At, Kind: kind, Name: name})
			}
		}
	}
	out := make([]MCPServerStat, 0, len(mcp))
	for _, st := range mcp {
		out = append(out, *st)
	}
	return out, warnings
}

func getMCP(m map[string]*MCPServerStat, name string) *MCPServerStat {
	if m[name] == nil {
		m[name] = &MCPServerStat{Name: name}
	}
	return m[name]
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

var _ *sql.DB
