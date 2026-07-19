package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/tageecc/turnscope/internal/analyzer"
)

func TestOverviewFitsCommonTerminalWidths(t *testing.T) {
	for _, width := range []int{80, 120, 160} {
		m := Model{
			width: width, height: 42, screen: detailScreen,
			report: &analyzer.Report{
				Thread: analyzer.Thread{Title: "A representative Codex latency investigation", Model: "gpt-5.6-sol", ReasoningEffort: "medium"},
				Turn:   analyzer.TurnSummary{Duration: 2*time.Minute + 14*time.Second, TimeToFirstToken: 4 * time.Second, TimeToVisibleText: 49 * time.Second, VisibleOutputTime: 84 * time.Second, ToolWallTime: 9 * time.Second, ToolCumulativeTime: 11 * time.Second, ModelResidualTime: 41 * time.Second, ToolCount: 3, ModelRounds: 4},
				Turns:  []analyzer.TurnSummary{{}}, Tokens: analyzer.TokenUsage{ReasoningOutputTokens: 606},
			},
		}
		for i, line := range strings.Split(m.View(), "\n") {
			if got := lipgloss.Width(line); got > width {
				t.Fatalf("width %d: line %d renders at %d cells: %q", width, i, got, line)
			}
		}
	}
}

func TestSessionListDoesNotWrapWideCharacters(t *testing.T) {
	for _, width := range []int{80, 160} {
		m := Model{
			width: width, height: 30, screen: sessionsScreen,
			threads: []analyzer.Thread{{
				Title: "现在有个非常大的问题是，我们需要分析一个包含中文字符的超长会话标题，并确保它保持单行显示",
				Model: "gpt-5.6-sol", ReasoningEffort: "medium", UpdatedAt: time.Now(),
			}},
		}
		for i, line := range strings.Split(m.View(), "\n") {
			if got := lipgloss.Width(line); got > width {
				t.Fatalf("width %d: line %d renders at %d cells: %q", width, i, got, line)
			}
		}
	}
}

func TestFilteredThreads(t *testing.T) {
	m := Model{
		query: "MAX",
		threads: []analyzer.Thread{
			{ID: "one", Title: "Latency investigation", Model: "gpt-5.6-sol", ReasoningEffort: "max"},
			{ID: "two", Title: "Release notes", Model: "gpt-5.6-sol", ReasoningEffort: "medium"},
		},
	}
	got := m.filteredThreads()
	if len(got) != 1 || got[0].ID != "one" {
		t.Fatalf("filteredThreads() = %#v, want thread one", got)
	}

	m.query = "release"
	got = m.filteredThreads()
	if len(got) != 1 || got[0].ID != "two" {
		t.Fatalf("filteredThreads() = %#v, want thread two", got)
	}
}

func TestVerticalRuleDoesNotWrapContent(t *testing.T) {
	content := dataRow("Rounds", "80", "requests", 38)
	rendered := verticalRule(content, 41)
	if got := len(strings.Split(rendered, "\n")); got != 1 {
		t.Fatalf("verticalRule() rendered %d lines, want 1: %q", got, rendered)
	}
	if got := lipgloss.Width(rendered); got != 41 {
		t.Fatalf("verticalRule() rendered at %d cells, want 41", got)
	}
}

func TestSlashStartsSessionFilterWithPastedQuery(t *testing.T) {
	m := Model{screen: sessionsScreen}
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/latency")})
	got := updated.(Model)
	if !got.filtering || got.query != "latency" {
		t.Fatalf("filter state = (%v, %q), want (true, %q)", got.filtering, got.query, "latency")
	}
}

func TestAllTabsFitCommonTerminalWidths(t *testing.T) {
	now := time.Now()
	report := &analyzer.Report{
		Thread: analyzer.Thread{Title: "一个很长的 Codex latency investigation 会话标题", Model: "gpt-5.6-sol", ReasoningEffort: "max"},
		Turn:   analyzer.TurnSummary{StartedAt: now, Duration: 2 * time.Minute, ToolWallTime: 9 * time.Second, ModelResidualTime: 80 * time.Second, VisibleOutputTime: 31 * time.Second, ToolCount: 2, ModelRounds: 4},
		Turns: []analyzer.TurnSummary{
			{Duration: 15 * time.Second}, {Duration: 80 * time.Second}, {Duration: 2 * time.Minute},
		},
		TurnIndex:  2,
		Timeline:   []analyzer.TimelineEvent{{At: now.Add(time.Second), Kind: "tool", Name: "mcp__server__long_tool_name", Detail: "long event detail", Duration: 2 * time.Second}},
		Tools:      []analyzer.ToolCall{{Name: "mcp__server__tool", Source: "mcp", Skill: "a-long-skill-name", AttributionConfidence: "inferred", Duration: 2 * time.Second}},
		Skills:     []analyzer.SkillStat{{Name: "a-long-skill-name", Calls: 2, ToolTime: 2 * time.Second, WallTime: 3 * time.Second, DirectMatches: 1, InferredMatches: 1}},
		MCPServers: []analyzer.MCPServerStat{{Name: "a-long-mcp-server-name", ToolCount: 20, StartupComplete: true, Cached: true, Calls: 3, CallTime: 5 * time.Second}},
		Tokens:     analyzer.TokenUsage{InputTokens: 100000, CachedInputTokens: 90000, OutputTokens: 5000, ReasoningOutputTokens: 4000, ContextWindow: 200000},
	}
	for _, width := range []int{80, 120, 160} {
		for tab := range tabs {
			m := Model{width: width, height: 36, screen: detailScreen, tab: tab, report: report}
			view := m.View()
			for i, line := range strings.Split(view, "\n") {
				if got := lipgloss.Width(line); got > width {
					t.Fatalf("width %d tab %d: line %d renders at %d cells: %q", width, tab, i, got, line)
				}
			}
			if got := lipgloss.Height(view); got > m.height {
				t.Fatalf("width %d tab %d: view renders at %d rows, want at most %d", width, tab, got, m.height)
			}
		}
	}
}

func TestRevealAnimationProgressesAndSettles(t *testing.T) {
	m := Model{motion: true, report: &analyzer.Report{}}
	if cmd := m.startReveal(); cmd == nil || !m.revealing || m.reveal != 0 {
		t.Fatalf("startReveal() did not initialize animation: %#v", m)
	}
	for range 20 {
		updated, _ := m.Update(revealTickMsg(time.Now()))
		m = updated.(Model)
	}
	if m.revealing || m.reveal != 1 || m.revealProgress() != 1 {
		t.Fatalf("reveal did not settle: revealing=%v reveal=%v progress=%v", m.revealing, m.reveal, m.revealProgress())
	}
}

func TestLoadingViewPinsFooterAndFitsTerminal(t *testing.T) {
	for _, tc := range []struct {
		width  int
		height int
	}{{80, 8}, {80, 28}, {120, 34}} {
		m := Model{
			width: tc.width, height: tc.height, screen: detailScreen, loading: true,
			selectedID: "selected",
			threads:    []analyzer.Thread{{ID: "selected", Title: "A selected Codex session with a long title"}},
		}
		view := m.View()
		if got := lipgloss.Height(view); got != tc.height {
			t.Fatalf("%dx%d loading view has %d rows", tc.width, tc.height, got)
		}
		for i, line := range strings.Split(view, "\n") {
			if got := lipgloss.Width(line); got > tc.width {
				t.Fatalf("%dx%d line %d renders at %d cells", tc.width, tc.height, i, got)
			}
		}
		lines := strings.Split(view, "\n")
		if !strings.Contains(lines[len(lines)-1], "view") {
			t.Fatalf("%dx%d footer is not pinned to the last row: %q", tc.width, tc.height, lines[len(lines)-1])
		}
	}
}

func TestLoadingTrackMovesWithoutChangingWidth(t *testing.T) {
	m := Model{motion: true, spinner: 1}
	first := m.loadingTrack(24)
	m.spinner = 8
	second := m.loadingTrack(24)
	if first == second {
		t.Fatal("loading track did not move")
	}
	if lipgloss.Width(first) != 24 || lipgloss.Width(second) != 24 {
		t.Fatalf("loading track widths = %d, %d", lipgloss.Width(first), lipgloss.Width(second))
	}
}

func TestTimelineModesRenderAndFit(t *testing.T) {
	report := timelineTestReport()
	cases := []struct {
		mode timelineViewMode
		want string
	}{
		{timelineWaterfall, "DURATION"},
		{timelineTracks, "TRACK"},
		{timelineFlame, "FLAME ALLOCATION"},
	}
	for _, width := range []int{80, 120, 160} {
		for _, tc := range cases {
			m := Model{
				width: width, height: 36, screen: detailScreen, tab: 1,
				report: report, timelineMode: tc.mode, timelineZoom: 1,
			}
			view := m.View()
			if !strings.Contains(view, tc.want) {
				t.Fatalf("width %d mode %d does not contain %q", width, tc.mode, tc.want)
			}
			for i, line := range strings.Split(view, "\n") {
				if got := lipgloss.Width(line); got > width {
					t.Fatalf("width %d mode %d: line %d renders at %d cells: %q", width, tc.mode, i, got, line)
				}
			}
			if got := lipgloss.Height(view); got > m.height {
				t.Fatalf("width %d mode %d: view renders at %d rows\n%s", width, tc.mode, got, view)
			}

			m.timelineCursor = 2
			m.timelineInspector = true
			m.resetTimelineInspectorNavigation()
			inspected := m.View()
			if !strings.Contains(inspected, "DETAIL") || !strings.Contains(inspected, `"selector": "#submit"`) {
				t.Fatalf("width %d mode %d clipped the inspector:\n%s", width, tc.mode, inspected)
			}
			for i, line := range strings.Split(inspected, "\n") {
				if got := lipgloss.Width(line); got > width {
					t.Fatalf("inspector width %d mode %d: line %d renders at %d cells: %q", width, tc.mode, i, got, line)
				}
			}
			if got := lipgloss.Height(inspected); got > m.height {
				t.Fatalf("inspector width %d mode %d: view renders at %d rows", width, tc.mode, got)
			}
		}
	}
}

func TestTimelineZoomPanFilterAndInspector(t *testing.T) {
	m := Model{
		width: 120, height: 36, screen: detailScreen, tab: 1,
		report: timelineTestReport(), timelineZoom: 1,
	}

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'+'}})
	m = updated.(Model)
	if m.timelineZoom <= 1 || m.timelineViewport().duration >= m.timelineViewport().total {
		t.Fatalf("zoom did not narrow viewport: zoom=%v viewport=%#v", m.timelineZoom, m.timelineViewport())
	}

	beforePan := m.timelineOffset
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})
	m = updated.(Model)
	if m.timelineOffset <= beforePan {
		t.Fatalf("pan did not advance viewport: before=%v after=%v", beforePan, m.timelineOffset)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	m = updated.(Model)
	if m.timelineZoom != 1 || m.timelineOffset != 0 {
		t.Fatalf("fit did not restore full viewport: zoom=%v offset=%v", m.timelineZoom, m.timelineOffset)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/mcp")})
	m = updated.(Model)
	if !m.timelineFiltering || m.timelineQuery != "mcp" || len(m.timelineEvents()) != 1 {
		t.Fatalf("timeline filter state = filtering:%v query:%q events:%d", m.timelineFiltering, m.timelineQuery, len(m.timelineEvents()))
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if !m.timelineInspector {
		t.Fatal("enter did not open the selected event inspector")
	}
}

func TestTimelineCriticalFilterAndTurnMarkers(t *testing.T) {
	m := Model{report: timelineTestReport(), timelineZoom: 1}
	if got := m.timelineEventDuration(m.report.Timeline[0]); got != m.report.Turn.Duration {
		t.Fatalf("turn start duration = %v, want %v", got, m.report.Turn.Duration)
	}
	completed := m.report.Timeline[len(m.report.Timeline)-1]
	if got := m.timelineEventDuration(completed); got != 0 {
		t.Fatalf("turn completion rendered as %v duration, want point marker", got)
	}
	all := len(m.timelineEvents())
	m.timelineCritical = true
	critical := len(m.timelineEvents())
	if critical >= all || critical != all-1 {
		t.Fatalf("critical filter kept %d of %d events, want one point event removed", critical, all)
	}
	if got := m.timelineViewport().total; got != m.report.Turn.Duration {
		t.Fatalf("timeline total = %v, want turn duration %v", got, m.report.Turn.Duration)
	}
}

func TestTimelineInspectorShowsReasoningAndToolIO(t *testing.T) {
	m := Model{
		width: 120, height: 36, screen: detailScreen, tab: 1,
		report: timelineTestReport(), timelineZoom: 1, timelineCursor: 1, timelineInspector: true,
	}
	m.resetTimelineInspectorNavigation()
	if view := m.View(); !strings.Contains(view, "Inspect timing evidence") || !strings.Contains(view, "● reasoning") {
		t.Fatalf("reasoning inspector did not render recorded content:\n%s", view)
	}

	m.timelineCursor = 2
	m.resetTimelineInspectorNavigation()
	if m.timelineInspectTab != 1 {
		t.Fatalf("tool inspector opened pane %d, want input pane", m.timelineInspectTab)
	}
	view := m.View()
	if !strings.Contains(view, `"selector": "#submit"`) || !strings.Contains(view, "● input") {
		t.Fatalf("tool input pane did not render pretty JSON:\n%s", view)
	}

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	m = updated.(Model)
	if view = m.View(); !strings.Contains(view, "clicked") || !strings.Contains(view, "● output") {
		t.Fatalf("tool output pane did not render output:\n%s", view)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	m = updated.(Model)
	if m.timelineInspectY == 0 {
		t.Fatal("page down did not scroll long inspector output")
	}
	for i, line := range strings.Split(m.View(), "\n") {
		if got := lipgloss.Width(line); got > m.width {
			t.Fatalf("inspector line %d renders at %d cells", i, got)
		}
	}
}

func TestInspectorSanitizesTerminalControlSequences(t *testing.T) {
	got := prettyInspectorContent("ok\x1b[31m red\x1b[0m\x00done")
	if got != "ok reddone" {
		t.Fatalf("sanitized inspector content = %q", got)
	}
}

func timelineTestReport() *analyzer.Report {
	now := time.Date(2026, time.July, 19, 12, 0, 0, 0, time.Local)
	return &analyzer.Report{
		Thread: analyzer.Thread{Title: "Timeline interaction fixture", Model: "gpt-5.6-sol", ReasoningEffort: "max"},
		Turn: analyzer.TurnSummary{
			StartedAt: now, Duration: 20 * time.Second, ModelResidualTime: 13 * time.Second,
			ToolWallTime: 5 * time.Second, ToolCumulativeTime: 6 * time.Second, VisibleOutputTime: 2 * time.Second,
		},
		Turns: []analyzer.TurnSummary{{Duration: 20 * time.Second}},
		Timeline: []analyzer.TimelineEvent{
			{At: now, Kind: "turn", Name: "Turn started"},
			{At: now.Add(3 * time.Second), Kind: "reasoning", Name: "Reasoning summary", Content: "Inspect timing evidence before choosing a fix."},
			{At: now.Add(6 * time.Second), End: now.Add(11 * time.Second), Duration: 5 * time.Second, Kind: "tool", Name: "mcp__browser__click", Detail: "browser", CallID: "call-1"},
			{At: now.Add(14 * time.Second), Kind: "output", Name: "Agent message", Content: "Finished rendering the result."},
			{At: now.Add(20 * time.Second), Kind: "turn", Name: "Turn completed", Duration: 20 * time.Second},
		},
		Tools: []analyzer.ToolCall{{
			CallID: "call-1", Name: "mcp__browser__click", Input: `{"selector":"#submit"}`,
			Output: "clicked\n" + strings.Repeat("result line\n", 40), OutputBytes: 492,
			Duration: 5 * time.Second, Success: true, Skill: "browser", AttributionConfidence: "direct", MCPServer: "browser",
		}},
		Skills: []analyzer.SkillStat{{Name: "browser", ToolTime: 5 * time.Second}},
		Tokens: analyzer.TokenUsage{OutputTokens: 800, ReasoningOutputTokens: 500},
	}
}
