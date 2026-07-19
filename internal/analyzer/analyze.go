package analyzer

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func (s *Store) Analyze(threadID string) (*Report, error) {
	return s.AnalyzeTurn(threadID, -1)
}

func (s *Store) AnalyzeTurn(threadID string, turnIndex int) (*Report, error) {
	thread, err := s.getThread(threadID)
	if err != nil {
		return nil, fmt.Errorf("find thread %s: %w", threadID, err)
	}
	rd, err := parseRollout(thread.RolloutPath)
	if err != nil {
		return nil, fmt.Errorf("parse rollout: %w", err)
	}
	logs, err := s.loadLogs(threadID)
	if err != nil {
		return nil, fmt.Errorf("read Codex logs: %w", err)
	}
	mcp, warnings := applyLogs(rd, logs)
	tools := sortedTools(rd.Tools)
	attribSkills(tools)
	turns := make([]TurnSummary, 0, len(rd.TurnOrder))
	for _, id := range rd.TurnOrder {
		t := *rd.Turns[id]
		finalizeTurn(&t, tools, rd.Timeline)
		turns = append(turns, t)
	}
	if len(turns) == 0 {
		return nil, fmt.Errorf("no turns found in %s", thread.RolloutPath)
	}
	if turnIndex < 0 || turnIndex >= len(turns) {
		turnIndex = len(turns) - 1
	}
	turn := turns[turnIndex]
	// A running turn may not yet have task_complete; use the latest event as its temporary end.
	if turn.Duration == 0 && !turn.StartedAt.IsZero() && len(rd.Timeline) > 0 {
		turn.CompletedAt = rd.Timeline[len(rd.Timeline)-1].At
		turn.Duration = turn.CompletedAt.Sub(turn.StartedAt)
		finalizeTurn(&turn, tools, rd.Timeline)
		turns[turnIndex] = turn
	}
	filterTimeline := filterEventsForTurn(rd.Timeline, turn)
	filterTools := filterToolsForTurn(tools, turn.ID)
	for i := range filterTimeline {
		if filterTimeline[i].CallID == "" {
			continue
		}
		for _, tool := range filterTools {
			if tool.CallID == filterTimeline[i].CallID {
				filterTimeline[i].End = tool.FinishedAt
				filterTimeline[i].Duration = tool.Duration
				filterTimeline[i].Detail = firstNonEmpty(tool.Skill, tool.Source)
				break
			}
		}
	}
	skills := aggregateSkills(filterTools)
	for i := range mcp {
		mcp[i].Calls = 0
		mcp[i].CallTime = 0
	}
	for _, tool := range filterTools {
		if tool.MCPServer == "" {
			continue
		}
		for i := range mcp {
			if mcp[i].Name == tool.MCPServer {
				mcp[i].Calls++
				mcp[i].CallTime += tool.Duration
				break
			}
		}
	}
	sort.Slice(mcp, func(i, j int) bool { return mcp[i].ToolCount > mcp[j].ToolCount })
	logDB := filepath.Join(s.home, "logs_2.sqlite")
	if fileSize(logDB) == 0 {
		logDB = filepath.Join(s.home, "sqlite", "logs_2.sqlite")
	}
	report := &Report{
		Thread: thread, Turn: turn, TurnIndex: turnIndex, Turns: turns, Timeline: filterTimeline,
		Tools: filterTools, Skills: skills, MCPServers: mcp,
		Tokens: rd.TokensByTurn[turn.ID], Warnings: dedupe(warnings),
		SourceStats: SourceStats{RolloutEvents: rd.Events, LogRows: len(logs), LogDBBytes: fileSize(logDB), LogWALBytes: fileSize(logDB + "-wal")},
	}
	return report, nil
}

func finalizeTurn(t *TurnSummary, tools []ToolCall, events []TimelineEvent) {
	var intervals [][2]time.Time
	for _, tool := range tools {
		if tool.TurnID != t.ID {
			continue
		}
		t.ToolCount++
		t.ToolCumulativeTime += tool.Duration
		if !tool.StartedAt.IsZero() && !tool.FinishedAt.IsZero() {
			start := tool.StartedAt
			if tool.Duration > 0 {
				start = tool.FinishedAt.Add(-tool.Duration)
			}
			intervals = append(intervals, [2]time.Time{start, tool.FinishedAt})
		}
	}
	t.ToolWallTime = intervalUnion(intervals)
	var outputStart, outputEnd time.Time
	for _, e := range events {
		if !inTurn(e.At, *t) {
			continue
		}
		if e.Name == "codex.response.metadata" {
			t.ModelRounds++
		}
		if e.Name == "response.content_part.added" && outputStart.IsZero() {
			outputStart = e.At
		}
		if e.Name == "response.output_text.done" {
			outputEnd = e.At
		}
	}
	if !outputStart.IsZero() {
		t.TimeToVisibleText = outputStart.Sub(t.StartedAt)
	}
	if !outputStart.IsZero() && !outputEnd.IsZero() {
		t.VisibleOutputTime = outputEnd.Sub(outputStart)
	}
	if t.Duration > 0 {
		t.ModelResidualTime = t.Duration - t.ToolWallTime - t.VisibleOutputTime
		if t.ModelResidualTime < 0 {
			t.ModelResidualTime = 0
		}
	}
}

func intervalUnion(in [][2]time.Time) time.Duration {
	if len(in) == 0 {
		return 0
	}
	sort.Slice(in, func(i, j int) bool { return in[i][0].Before(in[j][0]) })
	start, end := in[0][0], in[0][1]
	var total time.Duration
	for _, x := range in[1:] {
		if !x[0].After(end) {
			if x[1].After(end) {
				end = x[1]
			}
			continue
		}
		total += end.Sub(start)
		start, end = x[0], x[1]
	}
	return total + end.Sub(start)
}

func attribSkills(tools []ToolCall) {
	activeByTurn := map[string]string{}
	for i := range tools {
		direct := skillFromInput(tools[i].Input)
		if direct != "" {
			activeByTurn[tools[i].TurnID] = direct
			tools[i].Skill = direct
			tools[i].AttributionConfidence = "direct"
			continue
		}
		if active := activeByTurn[tools[i].TurnID]; active != "" {
			tools[i].Skill = active
			tools[i].AttributionConfidence = "inferred"
		}
	}
}

func aggregateSkills(tools []ToolCall) []SkillStat {
	m := map[string]*SkillStat{}
	for _, t := range tools {
		if t.Skill == "" {
			continue
		}
		st := m[t.Skill]
		if st == nil {
			st = &SkillStat{Name: t.Skill, FirstAt: t.StartedAt}
			m[t.Skill] = st
		}
		st.Calls++
		st.ToolTime += t.Duration
		if t.AttributionConfidence == "direct" {
			st.DirectMatches++
		} else {
			st.InferredMatches++
		}
		if st.FirstAt.IsZero() || t.StartedAt.Before(st.FirstAt) {
			st.FirstAt = t.StartedAt
		}
		if t.FinishedAt.After(st.LastAt) {
			st.LastAt = t.FinishedAt
		}
	}
	var out []SkillStat
	for _, st := range m {
		st.WallTime = st.LastAt.Sub(st.FirstAt)
		out = append(out, *st)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ToolTime > out[j].ToolTime })
	return out
}

func filterToolsForTurn(tools []ToolCall, id string) []ToolCall {
	var out []ToolCall
	for _, t := range tools {
		if t.TurnID == id {
			out = append(out, t)
		}
	}
	return out
}

func filterEventsForTurn(events []TimelineEvent, t TurnSummary) []TimelineEvent {
	var out []TimelineEvent
	for _, e := range events {
		if inTurn(e.At, t) {
			out = append(out, e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}

func inTurn(at time.Time, t TurnSummary) bool {
	if at.Before(t.StartedAt.Add(-time.Second)) {
		return false
	}
	if !t.CompletedAt.IsZero() && at.After(t.CompletedAt.Add(time.Second)) {
		return false
	}
	return true
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func HumanDuration(d time.Duration) string {
	if d < time.Millisecond {
		return fmt.Sprintf("%.1fµs", float64(d)/float64(time.Microsecond))
	}
	if d < time.Second {
		return fmt.Sprintf("%.0fms", float64(d)/float64(time.Millisecond))
	}
	if d < time.Minute {
		return fmt.Sprintf("%.3fs", d.Seconds())
	}
	return fmt.Sprintf("%dm%05.2fs", int(d.Minutes()), d.Seconds()-float64(int(d.Minutes())*60))
}

func Bytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for x := n / unit; x >= unit; x /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

func FormatPlain(r *Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "TurnScope — %s\n\n", r.Thread.Title)
	fmt.Fprintf(&b, "Thread: %s\nModel: %s (%s)\n", r.Thread.ID, r.Thread.Model, r.Thread.ReasoningEffort)
	fmt.Fprintf(&b, "Total: %s\nTTFT: %s\nFirst visible: %s\nVisible output: %s\n", HumanDuration(r.Turn.Duration), HumanDuration(r.Turn.TimeToFirstToken), HumanDuration(r.Turn.TimeToVisibleText), HumanDuration(r.Turn.VisibleOutputTime))
	fmt.Fprintf(&b, "Tools: %d, wall %s, cumulative %s\nModel/orchestration residual: %s\n", r.Turn.ToolCount, HumanDuration(r.Turn.ToolWallTime), HumanDuration(r.Turn.ToolCumulativeTime), HumanDuration(r.Turn.ModelResidualTime))
	fmt.Fprintf(&b, "Tokens: input %d, cached %d, output %d, reasoning %d\n\n", r.Tokens.InputTokens, r.Tokens.CachedInputTokens, r.Tokens.OutputTokens, r.Tokens.ReasoningOutputTokens)
	for _, t := range r.Tools {
		fmt.Fprintf(&b, "  %-18s %10s  skill=%s source=%s\n", t.Name, HumanDuration(t.Duration), t.Skill, t.Source)
	}
	return b.String()
}
