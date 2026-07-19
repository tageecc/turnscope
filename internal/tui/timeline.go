package tui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"

	"github.com/tageecc/turnscope/internal/analyzer"
)

type timelineViewMode int

const (
	timelineWaterfall timelineViewMode = iota
	timelineTracks
	timelineFlame
	timelineModeCount
)

var timelineModeLabels = []string{"waterfall", "tracks", "flame"}

type timelineViewport struct {
	base     time.Time
	total    time.Duration
	start    time.Duration
	duration time.Duration
	end      time.Duration
	maxStart time.Duration
}

type timelineCell struct {
	char  rune
	color lipgloss.Color
	bold  bool
}

type allocationPart struct {
	label string
	value float64
	color lipgloss.Color
}

type timelineInspectorPane struct {
	label   string
	content string
}

func (m Model) timelineLines() []string {
	events := m.timelineEvents()
	viewport := m.timelineViewport()
	w := max(40, m.width-4)
	meta := fmt.Sprintf("%d events · %s–%s", len(events), formatTimelineMark(viewport.start), formatTimelineMark(viewport.end))
	lines := []string{
		"  " + sectionHeading("TIMELINE", meta, w),
		"  " + m.timelineModeLine(w),
		"  " + m.timelineOverview(events, viewport, w),
	}
	if m.timelineFiltering || m.timelineQuery != "" {
		lines = append(lines, "  "+m.timelineFilterLine(w))
	}
	lines = append(lines, "")

	var viewLines []string
	switch m.timelineMode {
	case timelineTracks:
		viewLines = m.timelineTrackLines(events, viewport, w)
	case timelineFlame:
		viewLines = m.timelineFlameLines(events, viewport, w)
	default:
		viewLines = m.timelineWaterfallLines(events, viewport, w)
	}
	selectionLines := m.timelineSelectionLines(events, w)
	// The inspector is a bottom drawer. Keep it visible even when Flame or
	// Tracks has more rows than the terminal can show.
	available := max(3, m.height-8)
	maxViewLines := max(0, available-len(lines)-len(selectionLines))
	if len(viewLines) > maxViewLines {
		viewLines = viewLines[:maxViewLines]
	}
	block := append(viewLines, selectionLines...)
	for _, line := range block {
		if line == "" {
			lines = append(lines, "")
			continue
		}
		lines = append(lines, "  "+line)
	}
	return lines
}

func (m Model) timelineModeLine(width int) string {
	views := make([]string, 0, len(timelineModeLabels))
	for i, label := range timelineModeLabels {
		if timelineViewMode(i) == m.timelineMode {
			views = append(views, lipgloss.NewStyle().Foreground(accent).Bold(true).Render("● "+label))
		} else {
			views = append(views, mutedSty.Render(label))
		}
	}
	left := strings.Join(views, "   ")
	flags := make([]string, 0, 2)
	if m.timelineCritical {
		flags = append(flags, lipgloss.NewStyle().Foreground(yellow).Render("◆ critical"))
	}
	if m.timelineQuery != "" {
		flags = append(flags, lipgloss.NewStyle().Foreground(accent).Render("⌕ filtered"))
	}
	right := strings.Join(flags, "  ")
	if right == "" {
		return left
	}
	gap := max(2, width-lipgloss.Width(left)-lipgloss.Width(right))
	return left + strings.Repeat(" ", gap) + right
}

func (m Model) timelineFilterLine(width int) string {
	cursor := ""
	if m.timelineFiltering {
		cursor = " "
		if !m.motion || m.cursorOn {
			cursor = lipgloss.NewStyle().Foreground(accent).Render("│")
		}
	}
	query := m.timelineQuery
	if query == "" {
		query = mutedSty.Render("filter events, tools, skills or MCP")
	}
	line := lipgloss.NewStyle().Foreground(accent).Render("⌕") + "  " + query + cursor
	return truncateANSI(line, width)
}

func (m Model) timelineOverview(events []analyzer.TimelineEvent, viewport timelineViewport, width int) string {
	label := mutedSty.Render("overview")
	railW := max(12, width-lipgloss.Width(label)-2)
	cells := make([]timelineCell, railW)
	for i := range cells {
		cells[i] = timelineCell{char: '─', color: subtle}
	}
	for _, event := range events {
		offset := event.At.Sub(viewport.base)
		if offset < 0 || offset > viewport.total {
			continue
		}
		index := durationColumn(offset, viewport.total, railW)
		cells[index] = timelineCell{char: '┴', color: secondary}
	}
	start := durationColumn(viewport.start, viewport.total, railW)
	end := durationColumn(viewport.end, viewport.total, railW)
	if end < start {
		end = start
	}
	for i := start; i <= end && i < railW; i++ {
		cells[i] = timelineCell{char: '━', color: accent}
	}
	if start < railW {
		cells[start] = timelineCell{char: '╺', color: accent, bold: true}
	}
	if end < railW {
		cells[end] = timelineCell{char: '╸', color: accent, bold: true}
	}
	if selected, ok := m.selectedTimelineEvent(events); ok {
		index := durationColumn(selected.At.Sub(viewport.base), viewport.total, railW)
		cells[index] = timelineCell{char: '◆', color: yellow, bold: true}
	}
	return label + "  " + renderTimelineCells(cells)
}

func (m Model) timelineWaterfallLines(events []analyzer.TimelineEvent, viewport timelineViewport, width int) []string {
	markerW, typeW, durationW := 2, 8, 10
	chartW := max(22, width/2)
	nameW := width - markerW - typeW - durationW - chartW - 6
	if nameW < 12 {
		chartW = max(18, chartW-(12-nameW))
		nameW = 12
	}
	header := lipgloss.NewStyle().Width(markerW).Render("") +
		lipgloss.NewStyle().Width(nameW).Render("NAME") + "  " +
		lipgloss.NewStyle().Width(typeW).Render("TYPE") + "  " +
		lipgloss.NewStyle().Width(durationW).Align(lipgloss.Right).Render("DURATION") + "  " +
		timelineRuler(viewport.start, viewport.end, chartW)
	lines := []string{mutedSty.Render(header), divider(width)}
	if len(events) == 0 {
		return append(lines, timelineEmptyState("No timeline events match the current filter."))
	}

	cursor := max(0, min(len(events)-1, m.timelineCursor))
	reserved := 17
	if m.timelineFiltering || m.timelineQuery != "" {
		reserved++
	}
	if m.timelineInspector {
		reserved += m.timelineInspectorHeight()
	}
	visible := max(2, m.height-reserved)
	start := max(0, cursor-visible/2)
	if start+visible > len(events) {
		start = max(0, len(events)-visible)
	}
	end := min(len(events), start+visible)
	for i := start; i < end; i++ {
		event := events[i]
		selected := i == cursor
		marker := lipgloss.NewStyle().Width(markerW).Foreground(subtle).Render(" ")
		nameStyle := lipgloss.NewStyle().Width(nameW).Foreground(secondary)
		if selected {
			marker = lipgloss.NewStyle().Width(markerW).Foreground(accent).Bold(true).Render("›")
			nameStyle = nameStyle.Foreground(text).Bold(true)
		}
		kind := timelineEventType(event)
		kindColor := timelineEventColor(event)
		row := marker + nameStyle.Render(truncate(timelineEventName(event), nameW)) + "  " +
			lipgloss.NewStyle().Width(typeW).Foreground(kindColor).Render(truncate(kind, typeW)) + "  " +
			lipgloss.NewStyle().Width(durationW).Align(lipgloss.Right).Foreground(text).Render(truncate(durationOrDash(m.timelineEventDuration(event)), durationW)) + "  " +
			m.renderTimelineEvent(event, viewport, chartW, selected)
		lines = append(lines, row)
	}
	return lines
}

func (m Model) timelineTrackLines(events []analyzer.TimelineEvent, viewport timelineViewport, width int) []string {
	labelW := min(16, max(10, width/7))
	chartW := max(18, width-labelW-2)
	lines := []string{
		lipgloss.NewStyle().Width(labelW).Foreground(muted).Render("TRACK") + "  " + timelineRuler(viewport.start, viewport.end, chartW),
		divider(width),
	}
	lanes := []struct {
		label string
		kind  string
	}{
		{"TURN", "turn"},
		{"MODEL", "model"},
		{"TOOLS", "tool"},
		{"MCP", "mcp"},
		{"INPUT", "input"},
		{"OUTPUT", "output"},
		{"SYSTEM", "system"},
	}
	selected, hasSelected := m.selectedTimelineEvent(events)
	for _, lane := range lanes {
		laneEvents := make([]analyzer.TimelineEvent, 0)
		for _, event := range events {
			if timelineLane(event) == lane.kind {
				laneEvents = append(laneEvents, event)
			}
		}
		if len(laneEvents) == 0 && lane.kind != "turn" {
			continue
		}
		labelColor := muted
		if hasSelected && timelineLane(selected) == lane.kind {
			labelColor = accent
		}
		row := lipgloss.NewStyle().Width(labelW).Foreground(labelColor).Bold(labelColor == accent).Render(lane.label) + "  " +
			m.renderTimelineTrack(laneEvents, selected, hasSelected, viewport, chartW)
		lines = append(lines, row)
	}
	if len(events) == 0 {
		lines = append(lines, timelineEmptyState("No timeline events match the current filter."))
	}
	return lines
}

func (m Model) timelineFlameLines(events []analyzer.TimelineEvent, _ timelineViewport, width int) []string {
	labelW := min(13, max(9, width/8))
	chartW := max(20, width-labelW-2)
	turn := m.report.Turn
	lines := []string{
		sectionHeading("FLAME ALLOCATION", "derived wall / cumulative", width),
		"",
		allocationRow("TURN", []allocationPart{{"turn", float64(turn.Duration), accent}}, labelW, chartW),
	}
	wall := []allocationPart{
		{"model", float64(turn.ModelResidualTime), accent},
		{"tools", float64(turn.ToolWallTime), blue},
		{"output", float64(turn.VisibleOutputTime), yellow},
	}
	lines = append(lines,
		allocationRow("WALL", wall, labelW, chartW),
		allocationLegend(wall, width),
	)

	toolParts := m.timelineToolAllocations()
	if len(toolParts) > 0 {
		lines = append(lines,
			"",
			allocationRow("TOOLS", toolParts, labelW, chartW),
			allocationLegend(toolParts, width),
		)
	}
	reasoning := m.report.Tokens.ReasoningOutputTokens
	visible := max64(0, m.report.Tokens.OutputTokens-reasoning)
	tokenParts := []allocationPart{
		{"reasoning", float64(reasoning), violet},
		{"visible", float64(visible), yellow},
	}
	if reasoning+visible > 0 {
		lines = append(lines,
			"",
			allocationRow("TOKENS", tokenParts, labelW, chartW),
			allocationLegend(tokenParts, width),
		)
	}
	note := "Wall is non-overlapping critical-path time; tool allocation is cumulative handler time."
	lines = append(lines, "", mutedSty.Render(truncate(note, width)))
	return lines
}

func (m Model) timelineSelectionLines(events []analyzer.TimelineEvent, width int) []string {
	selected, ok := m.selectedTimelineEvent(events)
	if !ok {
		return nil
	}
	offset := selected.At.Sub(m.timelineViewport().base)
	duration := m.timelineEventDuration(selected)
	left := lipgloss.NewStyle().Foreground(accent).Bold(true).Render("SELECTED") + "  " +
		lipgloss.NewStyle().Foreground(text).Bold(true).Render(truncate(timelineEventName(selected), max(8, width/2)))
	right := mutedSty.Render("+" + formatTimelineMark(offset) + "  ·  " + durationOrDash(duration))
	gap := max(2, width-lipgloss.Width(left)-lipgloss.Width(right))
	lines := []string{"", divider(width), left + strings.Repeat(" ", gap) + right}
	if !m.timelineInspector {
		return lines
	}
	return append(lines, m.timelineInspectorLines(selected, width)...)
}

func (m Model) timelineInspectorLines(event analyzer.TimelineEvent, width int) []string {
	panes := m.timelineInspectorPanes(event)
	if len(panes) == 0 {
		return nil
	}
	active := max(0, min(len(panes)-1, m.timelineInspectTab))
	inspectorHeight := m.timelineInspectorHeight()
	pageSize := max(1, inspectorHeight-1)
	body := wrapInspectorText(prettyInspectorContent(panes[active].content), max(1, width))
	if len(body) == 0 {
		body = []string{"— empty"}
	}
	maxScroll := max(0, len(body)-pageSize)
	scroll := max(0, min(maxScroll, m.timelineInspectY))
	end := min(len(body), scroll+pageSize)

	tabs := make([]string, 0, len(panes))
	for index, pane := range panes {
		if index == active {
			tabs = append(tabs, lipgloss.NewStyle().Foreground(accent).Bold(true).Render("● "+pane.label))
		} else {
			tabs = append(tabs, mutedSty.Render(pane.label))
		}
	}
	left := sectionLabel("DETAIL") + "  " + strings.Join(tabs, "   ")
	right := mutedSty.Render(fmt.Sprintf("lines %d–%d / %d", scroll+1, max(scroll+1, end), len(body)))
	gap := max(2, width-lipgloss.Width(left)-lipgloss.Width(right))
	header := left
	if lipgloss.Width(left)+lipgloss.Width(right)+2 <= width {
		header += strings.Repeat(" ", gap) + right
	}
	lines := []string{truncateANSI(header, width)}
	for _, line := range body[scroll:end] {
		lines = append(lines, softSty.Render(truncate(line, width)))
	}
	for len(lines) < inspectorHeight {
		lines = append(lines, "")
	}
	return lines[:inspectorHeight]
}

func (m Model) timelineInspectorPanes(event analyzer.TimelineEvent) []timelineInspectorPane {
	panes := []timelineInspectorPane{{label: "summary", content: m.timelineInspectorSummary(event)}}
	if event.Kind == "tool" {
		tool, ok := m.timelineToolForEvent(event)
		if ok {
			output := tool.Output
			if tool.OutputTruncated {
				output += fmt.Sprintf("\n\n[preview %s of %s recorded output]", analyzer.Bytes(int64(len(tool.Output))), analyzer.Bytes(int64(tool.OutputBytes)))
			}
			panes = append(panes,
				timelineInspectorPane{label: "input", content: tool.Input},
				timelineInspectorPane{label: "output", content: output},
			)
		}
		return panes
	}
	if event.Content != "" {
		label := "content"
		switch event.Kind {
		case "input":
			label = "prompt"
		case "output":
			label = "message"
		case "reasoning", "model":
			label = "reasoning"
		}
		panes = append([]timelineInspectorPane{{label: label, content: event.Content}}, panes...)
	}
	return panes
}

func (m Model) timelineInspectorSummary(event analyzer.TimelineEvent) string {
	viewport := m.timelineViewport()
	duration := m.timelineEventDuration(event)
	lines := []string{
		fmt.Sprintf("event      %s", timelineEventName(event)),
		fmt.Sprintf("kind       %s", timelineEventType(event)),
		fmt.Sprintf("started    %s  (+%s)", event.At.Format("15:04:05.000"), formatTimelineMark(event.At.Sub(viewport.base))),
		fmt.Sprintf("duration   %s", durationOrDash(duration)),
	}
	if event.CallID != "" {
		lines = append(lines, "call id    "+event.CallID)
	}
	if event.Detail != "" {
		lines = append(lines, "detail     "+oneLine(event.Detail))
	}
	if tool, ok := m.timelineToolForEvent(event); ok {
		status := "completed"
		if !tool.Success {
			status = "failed"
		}
		lines = append(lines,
			"tool       "+emptyDash(tool.Name),
			"status     "+status,
		)
		attributes := make([]string, 0, 4)
		if tool.Source != "" {
			attributes = append(attributes, "source "+tool.Source)
		}
		if tool.Skill != "" {
			attributes = append(attributes, "skill "+tool.Skill+confidenceSuffix(tool.AttributionConfidence))
		}
		if tool.MCPServer != "" {
			attributes = append(attributes, "mcp "+tool.MCPServer)
		}
		if len(attributes) > 0 {
			lines = append(lines, "routing    "+strings.Join(attributes, "  ·  "))
		}
		outputBytes := tool.OutputBytes
		if outputBytes == 0 {
			outputBytes = len(tool.Output)
		}
		outputLabel := analyzer.Bytes(int64(outputBytes))
		if tool.OutputTruncated {
			outputLabel += " (" + analyzer.Bytes(int64(len(tool.Output))) + " preview)"
		}
		lines = append(lines, fmt.Sprintf("payload    input %s  ·  output %s", analyzer.Bytes(int64(len(tool.Input))), outputLabel))
	}
	return strings.Join(lines, "\n")
}

func (m Model) timelineToolForEvent(event analyzer.TimelineEvent) (analyzer.ToolCall, bool) {
	if m.report == nil || event.CallID == "" {
		return analyzer.ToolCall{}, false
	}
	for _, tool := range m.report.Tools {
		if tool.CallID == event.CallID {
			return tool, true
		}
	}
	return analyzer.ToolCall{}, false
}

func (m Model) timelineInspectorHeight() int {
	desired := min(14, max(6, m.height/3))
	// Preserve at least two waterfall rows above the drawer on compact screens.
	desired = max(3, min(desired, max(3, m.height-19)))
	event, ok := m.selectedTimelineEvent(m.timelineEvents())
	if !ok {
		return desired
	}
	panes := m.timelineInspectorPanes(event)
	if len(panes) == 0 {
		return desired
	}
	active := max(0, min(len(panes)-1, m.timelineInspectTab))
	body := wrapInspectorText(prettyInspectorContent(panes[active].content), max(1, m.width-4))
	return max(3, min(desired, len(body)+1))
}

func (m Model) timelineInspectorPageSize() int {
	return max(1, m.timelineInspectorHeight()-1)
}

func (m *Model) toggleTimelineInspector() {
	m.timelineInspector = !m.timelineInspector
	if m.timelineInspector {
		m.resetTimelineInspectorNavigation()
	}
}

func (m *Model) resetTimelineInspectorNavigation() {
	m.timelineInspectTab = 0
	m.timelineInspectY = 0
	if !m.timelineInspector {
		return
	}
	event, ok := m.selectedTimelineEvent(m.timelineEvents())
	if !ok || event.Kind != "tool" {
		return
	}
	panes := m.timelineInspectorPanes(event)
	for index, pane := range panes {
		if pane.label == "input" {
			m.timelineInspectTab = index
			return
		}
	}
}

func (m *Model) cycleTimelineInspectorPane(direction int) {
	event, ok := m.selectedTimelineEvent(m.timelineEvents())
	if !ok {
		return
	}
	panes := m.timelineInspectorPanes(event)
	if len(panes) == 0 {
		return
	}
	m.timelineInspectTab = (m.timelineInspectTab + direction) % len(panes)
	if m.timelineInspectTab < 0 {
		m.timelineInspectTab += len(panes)
	}
	m.timelineInspectY = 0
}

func (m *Model) setTimelineInspectorPane(label string) {
	event, ok := m.selectedTimelineEvent(m.timelineEvents())
	if !ok {
		return
	}
	for index, pane := range m.timelineInspectorPanes(event) {
		if pane.label == label {
			m.timelineInspectTab = index
			m.timelineInspectY = 0
			return
		}
	}
}

func (m Model) timelineInspectorMaxScroll() int {
	event, ok := m.selectedTimelineEvent(m.timelineEvents())
	if !ok {
		return 0
	}
	panes := m.timelineInspectorPanes(event)
	if len(panes) == 0 {
		return 0
	}
	active := max(0, min(len(panes)-1, m.timelineInspectTab))
	body := wrapInspectorText(prettyInspectorContent(panes[active].content), max(1, m.width-4))
	return max(0, len(body)-m.timelineInspectorPageSize())
}

func (m *Model) scrollTimelineInspector(delta int) {
	maximum := m.timelineInspectorMaxScroll()
	m.timelineInspectY = max(0, min(maximum, m.timelineInspectY+delta))
}

func prettyInspectorContent(value string) string {
	value = sanitizeInspectorContent(value)
	trimmed := bytes.TrimSpace([]byte(value))
	if len(trimmed) == 0 {
		return "— empty"
	}
	if json.Valid(trimmed) {
		var pretty bytes.Buffer
		if json.Indent(&pretty, trimmed, "", "  ") == nil {
			return pretty.String()
		}
	}
	return strings.TrimRight(value, "\n")
}

func sanitizeInspectorContent(value string) string {
	value = ansi.Strip(value)
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	var out strings.Builder
	for _, r := range value {
		if r == '\n' || r == '\t' || r >= ' ' {
			out.WriteRune(r)
		}
	}
	return out.String()
}

func wrapInspectorText(value string, width int) []string {
	width = max(1, width)
	physical := strings.Split(value, "\n")
	lines := make([]string, 0, len(physical))
	for _, source := range physical {
		if source == "" {
			lines = append(lines, "")
			continue
		}
		var line strings.Builder
		lineWidth := 0
		flush := func() {
			lines = append(lines, line.String())
			line.Reset()
			lineWidth = 0
		}
		for _, r := range source {
			if r == '\t' {
				spaces := 4 - lineWidth%4
				for range spaces {
					if lineWidth+1 > width && line.Len() > 0 {
						flush()
					}
					line.WriteByte(' ')
					lineWidth++
				}
				continue
			}
			runeWidth := max(0, runewidth.RuneWidth(r))
			if lineWidth+runeWidth > width && line.Len() > 0 {
				flush()
			}
			line.WriteRune(r)
			lineWidth += runeWidth
		}
		if line.Len() > 0 {
			flush()
		}
	}
	return lines
}

func (m Model) renderTimelineEvent(event analyzer.TimelineEvent, viewport timelineViewport, width int, selected bool) string {
	cells := timelineGrid(width)
	m.paintTimelineEvent(cells, event, viewport, selected)
	return renderTimelineCells(cells)
}

func (m Model) renderTimelineTrack(events []analyzer.TimelineEvent, selected analyzer.TimelineEvent, hasSelected bool, viewport timelineViewport, width int) string {
	cells := timelineGrid(width)
	for _, event := range events {
		m.paintTimelineEvent(cells, event, viewport, hasSelected && sameTimelineEvent(event, selected))
	}
	return renderTimelineCells(cells)
}

func timelineGrid(width int) []timelineCell {
	cells := make([]timelineCell, width)
	for i := range cells {
		cells[i] = timelineCell{char: ' ', color: subtle}
	}
	for _, fraction := range []float64{0, .25, .5, .75, 1} {
		index := int(float64(width-1) * fraction)
		cells[index] = timelineCell{char: '┊', color: subtle}
	}
	return cells
}

func (m Model) paintTimelineEvent(cells []timelineCell, event analyzer.TimelineEvent, viewport timelineViewport, selected bool) {
	if len(cells) == 0 {
		return
	}
	start := event.At.Sub(viewport.base)
	duration := m.timelineEventDuration(event)
	end := start + duration
	if duration <= 0 {
		if start < viewport.start || start > viewport.end {
			return
		}
		index := durationColumn(start-viewport.start, viewport.duration, len(cells))
		cells[index] = timelineCell{char: '◆', color: timelineEventColor(event), bold: selected}
		return
	}
	if end < viewport.start || start > viewport.end {
		return
	}
	leftClipped := start < viewport.start
	rightClipped := end > viewport.end
	visibleStart := maxDuration(start, viewport.start)
	visibleEnd := minDuration(end, viewport.end)
	from := durationColumn(visibleStart-viewport.start, viewport.duration, len(cells))
	to := durationColumn(visibleEnd-viewport.start, viewport.duration, len(cells))
	if to < from {
		to = from
	}
	color := timelineEventColor(event)
	for i := from; i <= to && i < len(cells); i++ {
		cells[i] = timelineCell{char: '━', color: color, bold: selected}
	}
	if from == to {
		cells[from] = timelineCell{char: '◆', color: color, bold: selected}
		return
	}
	if leftClipped {
		cells[from] = timelineCell{char: '◀', color: color, bold: selected}
	} else {
		cells[from] = timelineCell{char: '╺', color: color, bold: selected}
	}
	if rightClipped {
		cells[to] = timelineCell{char: '▶', color: color, bold: selected}
	} else {
		cells[to] = timelineCell{char: '╸', color: color, bold: selected}
	}
}

func renderTimelineCells(cells []timelineCell) string {
	if len(cells) == 0 {
		return ""
	}
	var out strings.Builder
	start := 0
	for start < len(cells) {
		end := start + 1
		for end < len(cells) && cells[end].color == cells[start].color && cells[end].bold == cells[start].bold {
			end++
		}
		var segment strings.Builder
		for _, cell := range cells[start:end] {
			segment.WriteRune(cell.char)
		}
		out.WriteString(lipgloss.NewStyle().Foreground(cells[start].color).Bold(cells[start].bold).Render(segment.String()))
		start = end
	}
	return out.String()
}

func timelineRuler(start, end time.Duration, width int) string {
	width = max(1, width)
	cells := make([]rune, width)
	for i := range cells {
		cells[i] = ' '
	}
	placeTimelineLabel(cells, formatTimelineMark(start), 0)
	if width >= 28 {
		middle := start + (end-start)/2
		label := formatTimelineMark(middle)
		placeTimelineLabel(cells, label, max(0, width/2-len([]rune(label))/2))
	}
	right := formatTimelineMark(end)
	placeTimelineLabel(cells, right, max(0, width-len([]rune(right))))
	return mutedSty.Render(string(cells))
}

func placeTimelineLabel(cells []rune, label string, start int) {
	for i, r := range []rune(label) {
		if start+i >= 0 && start+i < len(cells) {
			cells[start+i] = r
		}
	}
}

func (m Model) timelineEvents() []analyzer.TimelineEvent {
	if m.report == nil {
		return nil
	}
	query := strings.ToLower(strings.TrimSpace(m.timelineQuery))
	events := make([]analyzer.TimelineEvent, 0, len(m.report.Timeline))
	for _, event := range m.report.Timeline {
		if m.timelineCritical && m.timelineEventDuration(event) <= 0 && event.Kind != "output" && event.Kind != "turn" {
			continue
		}
		if query != "" {
			haystack := strings.ToLower(strings.Join([]string{event.Kind, event.Name, event.Detail, event.Content, event.CallID}, " "))
			if !strings.Contains(haystack, query) {
				continue
			}
		}
		events = append(events, event)
	}
	return events
}

func (m Model) selectedTimelineEvent(events []analyzer.TimelineEvent) (analyzer.TimelineEvent, bool) {
	if len(events) == 0 {
		return analyzer.TimelineEvent{}, false
	}
	index := max(0, min(len(events)-1, m.timelineCursor))
	return events[index], true
}

func (m Model) timelineEventDuration(event analyzer.TimelineEvent) time.Duration {
	if event.Kind == "turn" {
		// The completion event carries the whole turn duration as metadata, but
		// its timestamp is the end of the turn. Render it as a point instead of
		// extending a second turn-length bar beyond the real viewport.
		if strings.Contains(strings.ToLower(event.Name), "start") && m.report != nil {
			return m.report.Turn.Duration
		}
		return 0
	}
	if event.Duration > 0 {
		return event.Duration
	}
	if !event.End.IsZero() && event.End.After(event.At) {
		return event.End.Sub(event.At)
	}
	return 0
}

func (m Model) timelineViewport() timelineViewport {
	if m.report == nil {
		return timelineViewport{total: time.Second, duration: time.Second, end: time.Second}
	}
	base := m.report.Turn.StartedAt
	if base.IsZero() && len(m.report.Timeline) > 0 {
		base = m.report.Timeline[0].At
	}
	total := m.report.Turn.Duration
	for _, event := range m.report.Timeline {
		end := event.At.Sub(base) + m.timelineEventDuration(event)
		if end > total {
			total = end
		}
	}
	if total <= 0 {
		total = time.Second
	}
	zoom := m.timelineZoom
	if zoom < 1 {
		zoom = 1
	}
	duration := time.Duration(float64(total) / zoom)
	if duration < time.Millisecond {
		duration = time.Millisecond
	}
	if duration > total {
		duration = total
	}
	maxStart := maxDuration(0, total-duration)
	start := minDuration(maxDuration(0, m.timelineOffset), maxStart)
	return timelineViewport{base: base, total: total, start: start, duration: duration, end: start + duration, maxStart: maxStart}
}

func (m *Model) moveTimelineCursor(delta int) {
	events := m.timelineEvents()
	if len(events) == 0 {
		m.timelineCursor = 0
		return
	}
	m.timelineCursor = max(0, min(len(events)-1, m.timelineCursor+delta))
	m.scroll = 0
	m.resetTimelineInspectorNavigation()
	m.ensureTimelineSelectionVisible()
}

func (m *Model) ensureTimelineSelectionVisible() {
	events := m.timelineEvents()
	selected, ok := m.selectedTimelineEvent(events)
	if !ok {
		return
	}
	viewport := m.timelineViewport()
	start := selected.At.Sub(viewport.base)
	end := start + m.timelineEventDuration(selected)
	if end <= start {
		end = start + viewport.duration/50
	}
	margin := viewport.duration / 10
	if start < viewport.start {
		m.timelineOffset = maxDuration(0, start-margin)
	} else if end > viewport.end {
		m.timelineOffset = minDuration(viewport.maxStart, end-viewport.duration+margin)
	}
}

func (m *Model) panTimeline(direction int) {
	viewport := m.timelineViewport()
	step := viewport.duration / 5
	if step <= 0 {
		step = time.Millisecond
	}
	m.timelineOffset = minDuration(viewport.maxStart, maxDuration(0, viewport.start+time.Duration(direction)*step))
}

func (m *Model) zoomTimeline(factor float64) {
	if m.report == nil || factor <= 0 {
		return
	}
	old := m.timelineViewport()
	zoom := m.timelineZoom
	if zoom < 1 {
		zoom = 1
	}
	newZoom := maxFloat(1, minFloat(64, zoom*factor))
	anchor := old.start + old.duration/2
	if selected, ok := m.selectedTimelineEvent(m.timelineEvents()); ok {
		anchor = selected.At.Sub(old.base) + m.timelineEventDuration(selected)/2
	}
	newDuration := time.Duration(float64(old.total) / newZoom)
	m.timelineZoom = newZoom
	m.timelineOffset = maxDuration(0, anchor-newDuration/2)
	viewport := m.timelineViewport()
	m.timelineOffset = minDuration(m.timelineOffset, viewport.maxStart)
}

func (m *Model) fitTimeline() {
	if m.timelineZoom > 1.01 {
		m.timelineZoom = 1
		m.timelineOffset = 0
		return
	}
	viewport := m.timelineViewport()
	selected, ok := m.selectedTimelineEvent(m.timelineEvents())
	if !ok {
		return
	}
	duration := m.timelineEventDuration(selected)
	if duration <= 0 {
		duration = viewport.total / 20
	}
	target := maxDuration(viewport.total/64, duration*5)
	target = minDuration(viewport.total, target)
	if target <= 0 {
		return
	}
	m.timelineZoom = maxFloat(1, minFloat(64, float64(viewport.total)/float64(target)))
	center := selected.At.Sub(viewport.base) + duration/2
	m.timelineOffset = maxDuration(0, center-target/2)
	updated := m.timelineViewport()
	m.timelineOffset = minDuration(m.timelineOffset, updated.maxStart)
}

func (m Model) timelineStatus() string {
	events := m.timelineEvents()
	position := "0/0"
	if len(events) > 0 {
		position = fmt.Sprintf("%d/%d", max(0, min(len(events)-1, m.timelineCursor))+1, len(events))
	}
	zoom := m.timelineZoom
	if zoom < 1 {
		zoom = 1
	}
	label := timelineModeLabels[max(0, min(len(timelineModeLabels)-1, int(m.timelineMode)))]
	return fmt.Sprintf("%s · %.1f× · %s", label, zoom, position)
}

func (m Model) timelineToolAllocations() []allocationPart {
	if m.report == nil {
		return nil
	}
	parts := make([]allocationPart, 0)
	colors := []lipgloss.Color{accent, blue, violet, yellow, secondary}
	for i, skill := range m.report.Skills {
		if skill.ToolTime <= 0 {
			continue
		}
		parts = append(parts, allocationPart{skill.Name, float64(skill.ToolTime), colors[i%len(colors)]})
	}
	if len(parts) == 0 {
		byTool := map[string]time.Duration{}
		for _, tool := range m.report.Tools {
			byTool[tool.Name] += tool.Duration
		}
		for name, duration := range byTool {
			parts = append(parts, allocationPart{name, float64(duration), colors[len(parts)%len(colors)]})
		}
	}
	sort.Slice(parts, func(i, j int) bool {
		if parts[i].value == parts[j].value {
			return parts[i].label < parts[j].label
		}
		return parts[i].value > parts[j].value
	})
	if len(parts) > 5 {
		var other float64
		for _, part := range parts[4:] {
			other += part.value
		}
		parts = append(parts[:4], allocationPart{"other", other, muted})
	}
	return parts
}

func allocationRow(label string, parts []allocationPart, labelW, chartW int) string {
	return lipgloss.NewStyle().Width(labelW).Foreground(muted).Render(label) + "  " + renderAllocationBar(parts, chartW)
}

func renderAllocationBar(parts []allocationPart, width int) string {
	width = max(1, width)
	var total float64
	for _, part := range parts {
		if part.value > 0 {
			total += part.value
		}
	}
	if total <= 0 {
		return lipgloss.NewStyle().Foreground(subtle).Render(strings.Repeat("─", width))
	}
	remaining := width
	var out strings.Builder
	for i, part := range parts {
		if part.value <= 0 || remaining <= 0 {
			continue
		}
		segment := int(float64(width)*part.value/total + .5)
		if segment < 1 {
			segment = 1
		}
		if i == len(parts)-1 || segment > remaining {
			segment = remaining
		}
		out.WriteString(lipgloss.NewStyle().Foreground(part.color).Render(strings.Repeat("━", segment)))
		remaining -= segment
	}
	if remaining > 0 {
		out.WriteString(lipgloss.NewStyle().Foreground(subtle).Render(strings.Repeat("─", remaining)))
	}
	return out.String()
}

func allocationLegend(parts []allocationPart, width int) string {
	var total float64
	for _, part := range parts {
		if part.value > 0 {
			total += part.value
		}
	}
	if total <= 0 {
		return mutedSty.Render("—")
	}
	items := make([]string, 0, len(parts))
	for _, part := range parts {
		if part.value <= 0 {
			continue
		}
		pct := 100 * part.value / total
		items = append(items, lipgloss.NewStyle().Foreground(part.color).Render("●")+" "+mutedSty.Render(fmt.Sprintf("%s %.0f%%", truncate(part.label, 18), pct)))
	}
	return truncateANSI(strings.Join(items, "   "), width)
}

func timelineEmptyState(message string) string {
	return lipgloss.NewStyle().Foreground(muted).Italic(true).Render("— " + message)
}

func confidenceSuffix(confidence string) string {
	if confidence == "" {
		return ""
	}
	return " (" + confidence + ")"
}

func timelineEventName(event analyzer.TimelineEvent) string {
	name := oneLine(event.Name)
	detail := oneLine(event.Detail)
	if name == "" {
		name = detail
	}
	if strings.EqualFold(name, "Reasoning event") && event.Detail != "" {
		name = detail
	}
	if event.Kind == "tool" && detail != "" && !strings.EqualFold(detail, "started") &&
		!strings.Contains(strings.ToLower(name), strings.ToLower(detail)) {
		name += " · " + detail
	}
	if name == "" {
		name = "event"
	}
	return name
}

func timelineEventType(event analyzer.TimelineEvent) string {
	if isMCPEvent(event) {
		return "mcp"
	}
	switch event.Kind {
	case "reasoning", "model":
		return "model"
	case "output":
		return "output"
	case "input":
		return "input"
	case "tool":
		return "tool"
	case "turn":
		return "turn"
	default:
		return emptyDash(event.Kind)
	}
}

func timelineLane(event analyzer.TimelineEvent) string {
	if isMCPEvent(event) {
		return "mcp"
	}
	switch event.Kind {
	case "reasoning", "model":
		return "model"
	case "tool":
		return "tool"
	case "output":
		return "output"
	case "input":
		return "input"
	case "turn":
		return "turn"
	default:
		return "system"
	}
}

func timelineEventColor(event analyzer.TimelineEvent) lipgloss.Color {
	combined := strings.ToLower(event.Name + " " + event.Detail)
	if strings.Contains(combined, "error") || strings.Contains(combined, "fail") {
		return red
	}
	if isMCPEvent(event) {
		return violet
	}
	switch event.Kind {
	case "tool":
		return accent
	case "reasoning", "model":
		return blue
	case "output":
		return yellow
	case "input":
		return violet
	case "turn":
		return secondary
	default:
		return muted
	}
}

func isMCPEvent(event analyzer.TimelineEvent) bool {
	value := strings.ToLower(event.Name + " " + event.Detail)
	return strings.HasPrefix(strings.ToLower(event.Name), "mcp__") || strings.Contains(value, "mcp ") || strings.Contains(value, "mcp__")
}

func sameTimelineEvent(a, b analyzer.TimelineEvent) bool {
	if a.CallID != "" || b.CallID != "" {
		return a.CallID == b.CallID && a.At.Equal(b.At)
	}
	return a.At.Equal(b.At) && a.Name == b.Name && a.Kind == b.Kind
}

func durationColumn(value, total time.Duration, width int) int {
	if width <= 1 || total <= 0 {
		return 0
	}
	ratio := float64(value) / float64(total)
	ratio = maxFloat(0, minFloat(1, ratio))
	return int(ratio*float64(width-1) + .5)
}

func formatTimelineMark(duration time.Duration) string {
	if duration < 0 {
		duration = 0
	}
	if duration >= time.Hour {
		return fmt.Sprintf("%dh%02dm", int(duration.Hours()), int(duration.Minutes())%60)
	}
	if duration >= time.Minute {
		return fmt.Sprintf("%dm%02ds", int(duration.Minutes()), int(duration.Seconds())%60)
	}
	if duration >= 10*time.Second {
		return fmt.Sprintf("%.0fs", duration.Seconds())
	}
	if duration >= time.Second {
		return fmt.Sprintf("%.1fs", duration.Seconds())
	}
	return fmt.Sprintf("%dms", duration.Milliseconds())
}

func truncateANSI(value string, width int) string {
	if lipgloss.Width(value) <= width {
		return value
	}
	// Styled labels in this file are short. Re-rendering a stripped fallback
	// keeps narrow terminals stable without introducing background fills.
	return lipgloss.NewStyle().Foreground(muted).Render(truncate(stripANSI(value), width))
}

func stripANSI(value string) string {
	return ansi.Strip(value)
}

func minDuration(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}

func maxDuration(a, b time.Duration) time.Duration {
	if a > b {
		return a
	}
	return b
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
