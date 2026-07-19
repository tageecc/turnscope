package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"

	"github.com/tageecc/turnscope/internal/analyzer"
)

type screen int

const (
	sessionsScreen screen = iota
	detailScreen
)

var tabs = []string{"Overview", "Timeline", "Tools", "Skills", "MCP", "Tokens"}

type Model struct {
	store      *analyzer.Store
	threads    []analyzer.Thread
	report     *analyzer.Report
	screen     screen
	cursor     int
	scroll     int
	tab        int
	width      int
	height     int
	loading    bool
	err        error
	selectedID string
	filtering  bool
	query      string
	motion     bool
	spinner    int
	reveal     float64
	revealing  bool
	cursorOn   bool

	timelineMode       timelineViewMode
	timelineCursor     int
	timelineZoom       float64
	timelineOffset     time.Duration
	timelineInspector  bool
	timelineInspectTab int
	timelineInspectY   int
	timelineCritical   bool
	timelineFiltering  bool
	timelineQuery      string
}

type reportMsg struct {
	report *analyzer.Report
	err    error
}

type spinnerTickMsg time.Time
type revealTickMsg time.Time
type cursorTickMsg time.Time

func New(store *analyzer.Store, threads []analyzer.Thread, selectedID string) Model {
	return NewWithMotion(store, threads, selectedID, true)
}

func NewWithMotion(store *analyzer.Store, threads []analyzer.Thread, selectedID string, motion bool) Model {
	m := Model{store: store, threads: threads, selectedID: selectedID, motion: motion, reveal: 1, cursorOn: true, timelineZoom: 1}
	if selectedID != "" {
		m.screen = detailScreen
		m.loading = true
		for i, t := range threads {
			if t.ID == selectedID {
				m.cursor = i
				break
			}
		}
	}
	return m
}

func (m Model) Init() tea.Cmd {
	if m.loading {
		return m.loadingCmd(m.loadReport(m.selectedID))
	}
	return nil
}

func (m Model) loadReport(id string) tea.Cmd {
	return m.loadReportTurn(id, -1)
}

func (m Model) loadReportTurn(id string, turn int) tea.Cmd {
	return func() tea.Msg {
		r, err := m.store.AnalyzeTurn(id, turn)
		return reportMsg{report: r, err: err}
	}
}

func spinnerTick() tea.Cmd {
	return tea.Tick(72*time.Millisecond, func(t time.Time) tea.Msg { return spinnerTickMsg(t) })
}

func revealTick() tea.Cmd {
	return tea.Tick(28*time.Millisecond, func(t time.Time) tea.Msg { return revealTickMsg(t) })
}

func cursorTick() tea.Cmd {
	return tea.Tick(520*time.Millisecond, func(t time.Time) tea.Msg { return cursorTickMsg(t) })
}

func (m *Model) loadingCmd(cmd tea.Cmd) tea.Cmd {
	m.spinner = 0
	if !m.motion {
		return cmd
	}
	return tea.Batch(cmd, spinnerTick())
}

func (m *Model) startReveal() tea.Cmd {
	if !m.motion || m.report == nil || m.err != nil {
		m.reveal = 1
		m.revealing = false
		return nil
	}
	m.reveal = 0
	m.revealing = true
	return revealTick()
}

func (m *Model) startCursorBlink() tea.Cmd {
	m.cursorOn = true
	if !m.motion {
		return nil
	}
	return cursorTick()
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case reportMsg:
		m.loading = false
		m.report = msg.report
		m.err = msg.err
		m.scroll = 0
		m.timelineCursor = 0
		m.timelineZoom = 1
		m.timelineOffset = 0
		m.timelineInspector = false
		m.timelineInspectTab = 0
		m.timelineInspectY = 0
		return m, m.startReveal()
	case spinnerTickMsg:
		if m.loading && m.motion {
			m.spinner++
			return m, spinnerTick()
		}
	case revealTickMsg:
		if m.revealing && m.motion {
			m.reveal += 0.085
			if m.reveal >= 1 {
				m.reveal = 1
				m.revealing = false
				return m, nil
			}
			return m, revealTick()
		}
	case cursorTickMsg:
		if (m.filtering || m.timelineFiltering) && m.motion {
			m.cursorOn = !m.cursorOn
			return m, cursorTick()
		}
	case tea.KeyMsg:
		if m.screen == detailScreen && m.tab == 1 && m.timelineFiltering {
			if msg.Paste {
				m.timelineQuery += string(msg.Runes)
				m.timelineCursor = 0
				m.resetTimelineInspectorNavigation()
				m.cursorOn = true
				return m, nil
			}
			switch msg.String() {
			case "enter":
				m.timelineFiltering = false
			case "esc":
				m.timelineFiltering = false
				m.timelineQuery = ""
				m.timelineCursor = 0
			case "backspace":
				r := []rune(m.timelineQuery)
				if len(r) > 0 {
					m.timelineQuery = string(r[:len(r)-1])
					m.timelineCursor = 0
					m.cursorOn = true
				}
			case "ctrl+u":
				m.timelineQuery = ""
				m.timelineCursor = 0
				m.cursorOn = true
			default:
				if len(msg.Runes) > 0 && !msg.Alt {
					m.timelineQuery += string(msg.Runes)
					m.timelineCursor = 0
					m.cursorOn = true
				}
			}
			m.timelineOffset = 0
			m.scroll = 0
			m.resetTimelineInspectorNavigation()
			return m, nil
		}
		if m.screen == sessionsScreen && m.filtering {
			if msg.Paste {
				m.query += string(msg.Runes)
				m.cursor = 0
				m.cursorOn = true
				return m, nil
			}
			switch msg.String() {
			case "enter":
				m.filtering = false
			case "esc":
				m.filtering = false
				m.query = ""
				m.cursor = 0
			case "backspace":
				r := []rune(m.query)
				if len(r) > 0 {
					m.query = string(r[:len(r)-1])
					m.cursor = 0
					m.cursorOn = true
				}
			case "ctrl+u":
				m.query = ""
				m.cursor = 0
				m.cursorOn = true
			default:
				if len(msg.Runes) > 0 && !msg.Alt {
					m.query += string(msg.Runes)
					m.cursor = 0
					m.cursorOn = true
				}
			}
			return m, nil
		}
		if m.screen == sessionsScreen && len(msg.Runes) > 0 && !msg.Alt {
			input := string(msg.Runes)
			if strings.HasPrefix(input, "/") {
				m.filtering = true
				m.query += strings.TrimPrefix(input, "/")
				m.cursor = 0
				return m, m.startCursorBlink()
			}
		}
		if m.screen == detailScreen && m.tab == 1 && len(msg.Runes) > 0 && !msg.Alt {
			input := string(msg.Runes)
			if strings.HasPrefix(input, "/") {
				m.timelineFiltering = true
				m.timelineQuery += strings.TrimPrefix(input, "/")
				m.timelineCursor = 0
				m.resetTimelineInspectorNavigation()
				m.scroll = 0
				return m, m.startCursorBlink()
			}
		}
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "esc":
			if m.screen == detailScreen {
				if m.tab == 1 && m.timelineInspector {
					m.timelineInspector = false
				} else if m.tab == 1 && m.timelineQuery != "" {
					m.timelineQuery = ""
					m.timelineCursor = 0
					m.resetTimelineInspectorNavigation()
				} else {
					m.screen = sessionsScreen
					m.scroll = 0
					m.err = nil
				}
			} else if m.query != "" {
				m.query = ""
				m.cursor = 0
			}
		case "backspace":
			if m.screen == detailScreen {
				if m.tab == 1 && m.timelineInspector {
					m.timelineInspector = false
				} else {
					m.screen = sessionsScreen
					m.scroll = 0
					m.err = nil
				}
			}
		case "enter":
			items := m.filteredThreads()
			if m.screen == sessionsScreen && len(items) > 0 {
				m.selectedID = items[m.cursor].ID
				m.screen, m.loading, m.err = detailScreen, true, nil
				return m, m.loadingCmd(m.loadReport(m.selectedID))
			} else if m.screen == detailScreen && m.tab == 1 && len(m.timelineEvents()) > 0 {
				m.toggleTimelineInspector()
			}
		case "r":
			if m.screen == detailScreen && m.selectedID != "" {
				m.loading, m.err = true, nil
				turn := -1
				if m.report != nil {
					turn = m.report.TurnIndex
				}
				return m, m.loadingCmd(m.loadReportTurn(m.selectedID, turn))
			}
		case "[", "p":
			if m.screen == detailScreen && m.report != nil && m.report.TurnIndex > 0 {
				m.loading = true
				return m, m.loadingCmd(m.loadReportTurn(m.selectedID, m.report.TurnIndex-1))
			}
		case "]", "n":
			if m.screen == detailScreen && m.report != nil && m.report.TurnIndex < len(m.report.Turns)-1 {
				m.loading = true
				return m, m.loadingCmd(m.loadReportTurn(m.selectedID, m.report.TurnIndex+1))
			}
		case "up", "k":
			if m.screen == sessionsScreen {
				if m.cursor > 0 {
					m.cursor--
				}
			} else if m.tab == 1 {
				m.moveTimelineCursor(-1)
			} else if m.scroll > 0 {
				m.scroll--
			}
		case "down", "j":
			if m.screen == sessionsScreen {
				if m.cursor < len(m.filteredThreads())-1 {
					m.cursor++
				}
			} else if m.tab == 1 {
				m.moveTimelineCursor(1)
			} else {
				m.scroll++
			}
		case "pgup":
			step := max(1, m.height-10)
			if m.screen == sessionsScreen {
				m.cursor = max(0, m.cursor-step)
			} else if m.tab == 1 && m.timelineInspector {
				m.scrollTimelineInspector(-m.timelineInspectorPageSize())
			} else if m.tab == 1 {
				m.moveTimelineCursor(-step)
			} else {
				m.scroll = max(0, m.scroll-step)
			}
		case "pgdown":
			step := max(1, m.height-10)
			if m.screen == sessionsScreen {
				m.cursor = min(max(0, len(m.filteredThreads())-1), m.cursor+step)
			} else if m.tab == 1 && m.timelineInspector {
				m.scrollTimelineInspector(m.timelineInspectorPageSize())
			} else if m.tab == 1 {
				m.moveTimelineCursor(step)
			} else {
				m.scroll += step
			}
		case "home":
			if m.screen == sessionsScreen {
				m.cursor = 0
			} else if m.tab == 1 && m.timelineInspector {
				m.timelineInspectY = 0
			} else if m.tab == 1 {
				m.timelineCursor = 0
				m.resetTimelineInspectorNavigation()
				m.ensureTimelineSelectionVisible()
			} else {
				m.scroll = 0
			}
		case "end":
			if m.screen == sessionsScreen {
				m.cursor = max(0, len(m.filteredThreads())-1)
			} else if m.tab == 1 && m.timelineInspector {
				m.timelineInspectY = m.timelineInspectorMaxScroll()
			} else if m.tab == 1 {
				m.timelineCursor = max(0, len(m.timelineEvents())-1)
				m.resetTimelineInspectorNavigation()
				m.ensureTimelineSelectionVisible()
			} else {
				m.scroll = 1 << 20
			}
		case "tab":
			if m.screen == detailScreen && m.tab == 1 && m.timelineInspector {
				m.cycleTimelineInspectorPane(1)
			}
		case "shift+tab":
			if m.screen == detailScreen && m.tab == 1 && m.timelineInspector {
				m.cycleTimelineInspectorPane(-1)
			}
		case "i":
			if m.screen == detailScreen && m.tab == 1 && m.timelineInspector {
				m.setTimelineInspectorPane("input")
			}
		case "o":
			if m.screen == detailScreen && m.tab == 1 && m.timelineInspector {
				m.setTimelineInspectorPane("output")
			}
		case "s":
			if m.screen == detailScreen && m.tab == 1 && m.timelineInspector {
				m.setTimelineInspectorPane("summary")
			}
		case "ctrl+u":
			if m.screen == detailScreen && m.tab == 1 && m.timelineInspector {
				m.scrollTimelineInspector(-max(1, m.timelineInspectorPageSize()/2))
			}
		case "ctrl+d":
			if m.screen == detailScreen && m.tab == 1 && m.timelineInspector {
				m.scrollTimelineInspector(max(1, m.timelineInspectorPageSize()/2))
			}
		case "left":
			if m.screen == detailScreen && m.tab > 0 {
				m.tab--
				m.scroll = 0
				m.timelineFiltering = false
				return m, m.startReveal()
			}
		case "right":
			if m.screen == detailScreen && m.tab < len(tabs)-1 {
				m.tab++
				m.scroll = 0
				m.timelineFiltering = false
				return m, m.startReveal()
			}
		case "h":
			if m.screen == detailScreen && m.tab == 1 {
				m.panTimeline(-1)
			} else if m.screen == detailScreen && m.tab > 0 {
				m.tab--
				m.scroll = 0
				return m, m.startReveal()
			}
		case "l":
			if m.screen == detailScreen && m.tab == 1 {
				m.panTimeline(1)
			} else if m.screen == detailScreen && m.tab < len(tabs)-1 {
				m.tab++
				m.scroll = 0
				return m, m.startReveal()
			}
		case "+", "=":
			if m.screen == detailScreen && m.tab == 1 {
				m.zoomTimeline(1.5)
			}
		case "-", "_":
			if m.screen == detailScreen && m.tab == 1 {
				m.zoomTimeline(1 / 1.5)
			}
		case "v":
			if m.screen == detailScreen && m.tab == 1 {
				m.timelineMode = (m.timelineMode + 1) % timelineModeCount
				m.scroll = 0
				return m, m.startReveal()
			}
		case "f":
			if m.screen == detailScreen && m.tab == 1 {
				m.fitTimeline()
			}
		case "c":
			if m.screen == detailScreen && m.tab == 1 {
				m.timelineCritical = !m.timelineCritical
				m.timelineCursor = 0
				m.timelineOffset = 0
				m.resetTimelineInspectorNavigation()
			}
		case ",":
			if m.screen == detailScreen && m.tab == 1 {
				m.moveTimelineCursor(-1)
			}
		case ".":
			if m.screen == detailScreen && m.tab == 1 {
				m.moveTimelineCursor(1)
			}
		case "1", "2", "3", "4", "5", "6":
			if m.screen == detailScreen {
				next := int(msg.Runes[0] - '1')
				if next != m.tab {
					m.tab = next
					m.scroll = 0
					m.timelineFiltering = false
					return m, m.startReveal()
				}
			}
		case "g":
			if m.screen == sessionsScreen {
				m.cursor = 0
			} else if m.tab == 1 {
				m.timelineCursor = 0
				m.resetTimelineInspectorNavigation()
				m.ensureTimelineSelectionVisible()
			} else {
				m.scroll = 0
			}
		case "G":
			if m.screen == sessionsScreen {
				m.cursor = max(0, len(m.filteredThreads())-1)
			} else if m.tab == 1 {
				m.timelineCursor = max(0, len(m.timelineEvents())-1)
				m.resetTimelineInspectorNavigation()
				m.ensureTimelineSelectionVisible()
			} else {
				m.scroll = 1 << 20
			}
		}
	}
	return m, nil
}

var (
	text      = lipgloss.Color("#D8DEE9")
	secondary = lipgloss.Color("#AAB4C3")
	muted     = lipgloss.Color("#667085")
	subtle    = lipgloss.Color("#303846")
	accent    = lipgloss.Color("#5EEAD4")
	blue      = lipgloss.Color("#82AAFF")
	violet    = lipgloss.Color("#C4A7E7")
	yellow    = lipgloss.Color("#FFCB6B")
	red       = lipgloss.Color("#FF6B81")

	titleSty = lipgloss.NewStyle().Bold(true).Foreground(text)
	softSty  = lipgloss.NewStyle().Foreground(secondary)
	mutedSty = lipgloss.NewStyle().Foreground(muted)
	keySty   = lipgloss.NewStyle().Foreground(accent).Bold(true)
)

func (m Model) View() string {
	if m.width == 0 {
		return "Starting turnscope…"
	}
	var body string
	if m.screen == sessionsScreen {
		body = m.sessionsView()
	} else {
		body = m.detailView()
	}
	// Keep the terminal's own background. A profiler should feel native in the
	// user's terminal rather than painting opaque rectangles over it.
	return lipgloss.NewStyle().Foreground(text).Width(m.width).Height(m.height).Render(body)
}

func (m Model) header(subtitle string) string {
	brand := lipgloss.NewStyle().Foreground(accent).Bold(true).Render("◈") + " " + titleSty.Render("turnscope")
	rightW := max(8, m.width-lipgloss.Width(brand)-6)
	right := mutedSty.Render(truncate(subtitle, rightW))
	gap := max(1, m.width-lipgloss.Width(brand)-lipgloss.Width(right)-4)
	return "  " + brand + strings.Repeat(" ", gap) + right
}

func (m Model) footer(detail bool, status string) string {
	var help string
	if detail && m.tab == 1 && m.timelineFiltering {
		help = mutedSty.Render("filter timeline") + "   " + hint("enter", "apply") + "   " + hint("esc", "clear") + "   " + hint("ctrl+u", "reset")
	} else if detail && m.tab == 1 && m.timelineInspector {
		if m.width < 100 {
			help = hint("tab", "pane") + "   " + hint("pg↑/↓", "scroll") + "   " + hint("enter", "close") + "   " + hint("esc", "close")
		} else {
			help = hint("tab", "pane") + "   " + hint("s", "summary") + "   " + hint("i", "input") + "   " + hint("o", "output") + "   " + hint("pg↑/↓", "scroll") + "   " + hint("home/end", "edges") + "   " + hint("enter", "close")
		}
	} else if detail && m.tab == 1 {
		if m.width < 100 {
			help = hint("v", "view") + "   " + hint("j/k", "select") + "   " + hint("+/-", "zoom") + "   " + hint("f", "fit") + "   " + hint("esc", "back")
		} else {
			help = hint("v", "view") + "   " + hint("j/k", "select") + "   " + hint("h/l", "pan") + "   " + hint("+/-", "zoom") + "   " + hint("f", "fit") + "   " + hint("/", "filter") + "   " + hint("c", "critical") + "   " + hint("enter", "details")
		}
	} else if detail {
		if m.width < 100 {
			help = hint("←/→", "view") + "   " + hint("[/]", "turn") + "   " + hint("j/k", "scroll") + "   " + hint("esc", "back")
		} else {
			help = hint("←/→", "view") + "   " + hint("[/]", "turn") + "   " + hint("j/k", "scroll") + "   " + hint("r", "refresh") + "   " + hint("esc", "sessions") + "   " + hint("q", "quit")
		}
	} else if m.filtering {
		help = mutedSty.Render("type to filter") + "   " + hint("enter", "apply") + "   " + hint("esc", "clear") + "   " + hint("ctrl+u", "reset")
	} else {
		help = hint("↑/↓", "select") + "   " + hint("enter", "inspect") + "   " + hint("/", "filter") + "   " + hint("q", "quit")
	}
	if status == "" {
		return "  " + help
	}
	statusView := mutedSty.Render(status)
	gap := m.width - lipgloss.Width(help) - lipgloss.Width(statusView) - 4
	if gap < 3 {
		return "  " + help
	}
	return "  " + help + strings.Repeat(" ", gap) + statusView
}

func (m Model) sessionsView() string {
	items := m.filteredThreads()
	subtitle := fmt.Sprintf("%d sessions", len(m.threads))
	if m.query != "" {
		subtitle = fmt.Sprintf("%d of %d sessions", len(items), len(m.threads))
	}
	lines := []string{
		m.header(subtitle),
		"",
		"  " + sectionLabel("RECENT SESSIONS"),
		"  " + divider(max(1, m.width-4)),
	}
	if m.filtering || m.query != "" {
		cursor := ""
		if m.filtering {
			cursor = " "
			if !m.motion || m.cursorOn {
				cursor = lipgloss.NewStyle().Foreground(accent).Render("│")
			}
		}
		query := m.query
		if query == "" {
			query = mutedSty.Render("search sessions")
		}
		lines = append(lines, "", "  "+lipgloss.NewStyle().Foreground(accent).Render("⌕")+"  "+query+cursor, "")
	} else {
		lines = append(lines, "")
	}

	visible := max(1, m.height-len(lines)-2)
	start := 0
	if m.cursor >= visible {
		start = m.cursor - visible + 1
	}
	if len(items) == 0 {
		lines = append(lines, emptyState("No sessions match this filter."))
	}
	for i := start; i < len(items) && i < start+visible; i++ {
		lines = append(lines, "  "+sessionRow(items[i], i == m.cursor, max(1, m.width-4)))
	}
	for len(lines) < m.height-2 {
		lines = append(lines, "")
	}
	position := ""
	if len(items) > 0 {
		position = fmt.Sprintf("%d / %d", m.cursor+1, len(items))
	}
	lines = append(lines, m.footer(false, position))
	return strings.Join(lines, "\n")
}

func sessionRow(thread analyzer.Thread, selected bool, width int) string {
	markerW, ageW := 2, 15
	modelW := min(22, max(14, width/5))
	titleW := max(8, width-markerW-ageW-modelW-4)
	marker := lipgloss.NewStyle().Width(markerW).Foreground(subtle).Render(" ")
	if selected {
		marker = lipgloss.NewStyle().Width(markerW).Foreground(accent).Bold(true).Render("›")
	}
	age := lipgloss.NewStyle().Width(ageW).Foreground(muted).Render(thread.UpdatedAt.Format("Jan 02 15:04"))
	model := thread.Model
	if thread.ReasoningEffort != "" {
		model += "/" + thread.ReasoningEffort
	}
	modelStyle := lipgloss.NewStyle().Width(modelW).Foreground(muted)
	titleStyle := lipgloss.NewStyle().Width(titleW).Foreground(secondary)
	if selected {
		modelStyle = modelStyle.Foreground(accent)
		titleStyle = titleStyle.Foreground(text).Bold(true)
	}
	return marker + age + "  " + modelStyle.Render(truncate(model, modelW)) + "  " + titleStyle.Render(truncate(oneLine(thread.Title), titleW))
}

func (m Model) filteredThreads() []analyzer.Thread {
	query := strings.ToLower(strings.TrimSpace(m.query))
	if query == "" {
		return m.threads
	}
	filtered := make([]analyzer.Thread, 0, len(m.threads))
	for _, thread := range m.threads {
		haystack := strings.ToLower(strings.Join([]string{
			thread.Title,
			thread.Model,
			thread.ReasoningEffort,
			thread.CWD,
			thread.ID,
			thread.UpdatedAt.Format("2006-01-02 15:04"),
		}, " "))
		if strings.Contains(haystack, query) {
			filtered = append(filtered, thread)
		}
	}
	return filtered
}

func (m Model) detailView() string {
	if m.loading {
		return m.loadingView()
	}
	if m.err != nil {
		return m.header("error") + "\n\n " + redText(m.err.Error()) + "\n\n" + m.footer(true, "")
	}
	if m.report == nil {
		return m.header("no report")
	}
	r := m.report
	turnLabel := fmt.Sprintf("turn %d/%d · %s / %s", r.TurnIndex+1, len(r.Turns), r.Thread.Model, r.Thread.ReasoningEffort)
	lines := []string{m.header(turnLabel), "  " + truncate(oneLine(r.Thread.Title), max(20, m.width-4)), "", m.renderTabs(), "  " + divider(max(1, m.width-4)), ""}
	content := m.tabLines()
	available := max(3, m.height-len(lines)-2)
	maxScroll := max(0, len(content)-available)
	if m.scroll > maxScroll {
		m.scroll = maxScroll
	}
	end := min(len(content), m.scroll+available)
	if m.scroll < len(content) {
		lines = append(lines, content[m.scroll:end]...)
	}
	for len(lines) < m.height-1 {
		lines = append(lines, "")
	}
	position := ""
	if m.tab == 1 {
		position = m.timelineStatus()
	} else if maxScroll > 0 {
		position = fmt.Sprintf("scroll %d / %d", m.scroll+1, maxScroll+1)
	}
	lines = append(lines, m.footer(true, position))
	return strings.Join(lines, "\n")
}

func (m Model) loadingView() string {
	header := []string{m.header("reading telemetry")}
	if m.height >= 14 {
		title := m.selectedThreadTitle()
		if title == "" {
			title = "Selected Codex session"
		}
		header = append(header,
			"  "+truncate(title, max(20, m.width-4)),
			"",
			m.renderTabs(),
			"  "+divider(max(1, m.width-4)),
		)
	}
	bodyHeight := max(1, m.height-len(header)-1)
	block := m.loadingBlock(bodyHeight)
	body := lipgloss.Place(max(1, m.width), bodyHeight, lipgloss.Center, lipgloss.Center, block)
	return strings.Join(header, "\n") + "\n" + body + "\n" + m.footer(true, "local · read-only")
}

func (m Model) selectedThreadTitle() string {
	if m.report != nil && m.report.Thread.Title != "" {
		return oneLine(m.report.Thread.Title)
	}
	for _, thread := range m.threads {
		if thread.ID == m.selectedID {
			return oneLine(thread.Title)
		}
	}
	return ""
}

func (m Model) loadingBlock(availableHeight int) string {
	blockW := min(58, max(28, m.width-12))
	title := m.loadingPulse() + "  " + titleSty.Render("analyzing turn telemetry")
	track := m.loadingTrack(min(40, max(16, blockW-8)))
	meta := mutedSty.Render("rollout  ·  SQLite  ·  tools  ·  tokens")
	var lines []string
	switch {
	case availableHeight >= 5:
		lines = []string{title, meta, "", track}
	case availableHeight >= 3:
		lines = []string{title, "", track}
	default:
		lines = []string{title}
	}
	return lipgloss.NewStyle().Width(blockW).Align(lipgloss.Center).Render(strings.Join(lines, "\n"))
}

func (m Model) loadingPulse() string {
	frames := []string{"◇", "◈", "◆", "◈"}
	if !m.motion {
		return lipgloss.NewStyle().Foreground(accent).Bold(true).Render("◈")
	}
	return lipgloss.NewStyle().Foreground(accent).Bold(true).Render(frames[(m.spinner/3)%len(frames)])
}

func (m Model) loadingTrack(width int) string {
	width = max(8, width)
	segmentW := min(3, width)
	travel := max(1, width-segmentW)
	position := travel / 2
	if m.motion {
		cycle := max(1, travel*2)
		position = (m.spinner + travel/2) % cycle
		if position > travel {
			position = cycle - position
		}
	}
	return lipgloss.NewStyle().Foreground(subtle).Render(strings.Repeat("─", position)) +
		lipgloss.NewStyle().Foreground(accent).Render(strings.Repeat("━", segmentW)) +
		lipgloss.NewStyle().Foreground(subtle).Render(strings.Repeat("─", width-position-segmentW))
}

func (m Model) renderTabs() string {
	var out []string
	for i, t := range tabs {
		label := strings.ToLower(t)
		if i == m.tab {
			indicator := "●"
			if m.revealing && m.revealProgress() < 0.45 {
				indicator = "○"
			}
			out = append(out, lipgloss.NewStyle().Foreground(accent).Bold(true).Render(indicator+" "+label))
		} else {
			out = append(out, lipgloss.NewStyle().Foreground(muted).Render(label))
		}
	}
	return "  " + strings.Join(out, "   ")
}

func (m Model) tabLines() []string {
	switch m.tab {
	case 1:
		return m.timelineLines()
	case 2:
		return m.toolLines()
	case 3:
		return m.skillLines()
	case 4:
		return m.mcpLines()
	case 5:
		return m.tokenLines()
	default:
		return m.overviewLines()
	}
}

func (m Model) revealProgress() float64 {
	if !m.revealing || !m.motion {
		return 1
	}
	p := m.reveal
	if p < 0 {
		p = 0
	}
	if p > 1 {
		p = 1
	}
	// Ease out so motion lands quickly and never delays reading the data.
	return 1 - (1-p)*(1-p)*(1-p)
}

func (m Model) overviewLines() []string {
	r, t := m.report, m.report.Turn
	w := max(60, m.width-4)
	progress := m.revealProgress()
	metricW := max(14, w/4)
	top := lipgloss.JoinHorizontal(lipgloss.Top,
		metricBlock(analyzer.HumanDuration(t.Duration), "total", "wall clock", metricW, accent),
		metricBlock(dashZero(t.TimeToFirstToken), "first token", "model response", metricW, text),
		metricBlock(dashZero(t.TimeToVisibleText), "first visible", "answer latency", metricW, text),
		metricBlock(analyzer.HumanDuration(t.ToolWallTime), "tool path", fmt.Sprintf("%d calls", t.ToolCount), metricW, text),
	)
	var body string
	if w >= 108 {
		mainW := max(36, (w*68)/100)
		sideW := w - mainW - 3
		primary := criticalPathView(t, mainW, progress) + activityView(r, mainW)
		sidebar := sidebarView(r, sideW, progress)
		body = lipgloss.JoinHorizontal(lipgloss.Top, primary, "  ", verticalRule(sidebar, sideW))
	} else {
		primary := criticalPathView(t, w, progress) + activityView(r, w)
		sidebar := sidebarView(r, w, progress)
		body = primary + "\n\n" + divider(w) + "\n\n" + sidebar
	}
	lines := splitLines(indentBlock(top+"\n"+divider(w)+"\n\n"+body, "  "))
	if len(r.Warnings) > 0 {
		lines = append(lines, "", "  "+sectionLabel("OBSERVATIONS"))
		for _, w := range r.Warnings {
			lines = append(lines, "  "+yellowText("●")+" "+w)
		}
	}
	return lines
}

func activityView(r *analyzer.Report, width int) string {
	t := r.Turn
	return "\n\n" + sectionLabel("ACTIVITY") + "\n\n" + strings.Join([]string{
		dataRow("Model rounds", fmt.Sprint(t.ModelRounds), "sampling requests", width),
		dataRow("Tool cumulative", analyzer.HumanDuration(t.ToolCumulativeTime), "sum of handlers", width),
		dataRow("Output window", dashZero(t.VisibleOutputTime), "visible stream", width),
		dataRow("Reasoning tokens", comma(r.Tokens.ReasoningOutputTokens), "reported usage", width),
	}, "\n")
}

func (m Model) toolLines() []string {
	rowW := max(40, m.width-4)
	barW := max(8, min(22, rowW/6))
	numW, durationW, sourceW := 2, 11, 11
	nameW := max(10, rowW-numW-durationW-sourceW-barW-10)
	header := lipgloss.NewStyle().Width(numW).Render("#") + "   " +
		lipgloss.NewStyle().Width(durationW).Render("DURATION") + "   " +
		lipgloss.NewStyle().Width(sourceW).Render("SOURCE") + "  " +
		lipgloss.NewStyle().Width(nameW).Render("TOOL · SKILL") + "  " +
		lipgloss.NewStyle().Width(barW).Render("COST")
	lines := []string{"  " + titleSty.Render("Tool calls"), "  " + mutedSty.Render(header), ""}
	if len(m.report.Tools) == 0 {
		return append(lines, emptyState("No tool calls in this turn."))
	}
	var longest time.Duration
	for _, t := range m.report.Tools {
		if t.Duration > longest {
			longest = t.Duration
		}
	}
	for i, t := range m.report.Tools {
		skill := t.Skill
		if skill == "" {
			skill = "—"
		}
		if t.AttributionConfidence == "inferred" {
			skill += " ~"
		}
		description := t.Name + " · " + skill
		row := lipgloss.NewStyle().Width(numW).Foreground(muted).Render(fmt.Sprintf("%02d", i+1)) + "   " +
			lipgloss.NewStyle().Width(durationW).Foreground(text).Render(truncate(analyzer.HumanDuration(t.Duration), durationW)) + "   " +
			lipgloss.NewStyle().Width(sourceW).Foreground(muted).Render(truncate(emptyDash(t.Source), sourceW)) + "  " +
			lipgloss.NewStyle().Width(nameW).Foreground(secondary).Render(truncate(description, nameW)) + "  " +
			miniBar(t.Duration, longest, barW, accent, m.revealProgress())
		lines = append(lines, "  "+row)
	}
	lines = append(lines, "", "  "+mutedSty.Render("~ attribution inferred from the active Skill in the same turn"))
	return lines
}

func (m Model) skillLines() []string {
	rowW := max(40, m.width-4)
	markerW, callsW, timeW := 2, 5, 11
	evidenceW := min(18, max(11, rowW/7))
	nameW := max(10, rowW-markerW-callsW-2*timeW-evidenceW-8)
	header := lipgloss.NewStyle().Width(markerW).Render("") +
		lipgloss.NewStyle().Width(nameW).Render("SKILL") + "  " +
		lipgloss.NewStyle().Width(callsW).Align(lipgloss.Right).Render("CALLS") + "  " +
		lipgloss.NewStyle().Width(timeW).Align(lipgloss.Right).Render("TOOL TIME") + "  " +
		lipgloss.NewStyle().Width(timeW).Align(lipgloss.Right).Render("WALL SPAN") + "  " +
		lipgloss.NewStyle().Width(evidenceW).Render("DIRECT/INF")
	lines := []string{"  " + titleSty.Render("Skill attribution"), "  " + mutedSty.Render(header), ""}
	if len(m.report.Skills) == 0 {
		return append(lines, emptyState("No Skill-attributed calls in this turn."))
	}
	for _, s := range m.report.Skills {
		evidence := fmt.Sprintf("%d / %d", s.DirectMatches, s.InferredMatches)
		row := lipgloss.NewStyle().Width(markerW).Foreground(accent).Render("◆") +
			lipgloss.NewStyle().Width(nameW).Foreground(secondary).Render(truncate(s.Name, nameW)) + "  " +
			lipgloss.NewStyle().Width(callsW).Align(lipgloss.Right).Foreground(text).Render(fmt.Sprint(s.Calls)) + "  " +
			lipgloss.NewStyle().Width(timeW).Align(lipgloss.Right).Foreground(text).Render(truncate(analyzer.HumanDuration(s.ToolTime), timeW)) + "  " +
			lipgloss.NewStyle().Width(timeW).Align(lipgloss.Right).Foreground(text).Render(truncate(analyzer.HumanDuration(s.WallTime), timeW)) + "  " +
			lipgloss.NewStyle().Width(evidenceW).Foreground(muted).Render(truncate(evidence, evidenceW))
		lines = append(lines, "  "+row)
	}
	return lines
}

func (m Model) mcpLines() []string {
	rowW := max(40, m.width-4)
	toolsW, stateW, callsW, timeW := 5, min(18, max(14, rowW/6)), 5, 11
	serverW := max(10, rowW-toolsW-stateW-callsW-timeW-8)
	header := lipgloss.NewStyle().Width(serverW).Render("SERVER") + "  " +
		lipgloss.NewStyle().Width(toolsW).Align(lipgloss.Right).Render("TOOLS") + "  " +
		lipgloss.NewStyle().Width(stateW).Render("STATE") + "  " +
		lipgloss.NewStyle().Width(callsW).Align(lipgloss.Right).Render("CALLS") + "  " +
		lipgloss.NewStyle().Width(timeW).Align(lipgloss.Right).Render("CALL TIME")
	lines := []string{"  " + titleSty.Render("MCP servers"), "  " + mutedSty.Render(header), ""}
	if len(m.report.MCPServers) == 0 {
		return append(lines, emptyState("No MCP telemetry found for this session."))
	}
	for _, s := range m.report.MCPServers {
		state := "starting"
		stateColor := yellow
		if s.StartupComplete {
			state, stateColor = "ready", accent
		}
		if s.Cached {
			state += " · cached"
		}
		stateView := lipgloss.NewStyle().Width(stateW).Foreground(stateColor).Render(truncate("● "+state, stateW))
		row := lipgloss.NewStyle().Width(serverW).Foreground(secondary).Render(truncate(s.Name, serverW)) + "  " +
			lipgloss.NewStyle().Width(toolsW).Align(lipgloss.Right).Foreground(text).Render(fmt.Sprint(s.ToolCount)) + "  " +
			stateView + "  " +
			lipgloss.NewStyle().Width(callsW).Align(lipgloss.Right).Foreground(text).Render(fmt.Sprint(s.Calls)) + "  " +
			lipgloss.NewStyle().Width(timeW).Align(lipgloss.Right).Foreground(text).Render(truncate(analyzer.HumanDuration(s.CallTime), timeW))
		lines = append(lines, "  "+row)
	}
	lines = append(lines, "", "  "+mutedSty.Render("Loaded tool definitions affect context separately from actual call time."))
	return lines
}

func (m Model) tokenLines() []string {
	u := m.report.Tokens
	visible := u.OutputTokens - u.ReasoningOutputTokens
	if visible < 0 {
		visible = 0
	}
	cachePct := float64(0)
	if u.InputTokens > 0 {
		cachePct = 100 * float64(u.CachedInputTokens) / float64(u.InputTokens)
	}
	throughput := "—"
	if m.report.Turn.VisibleOutputTime > 0 {
		throughput = fmt.Sprintf("%.1f tok/s", float64(visible)/m.report.Turn.VisibleOutputTime.Seconds())
	}
	w := max(60, m.width-4)
	if w < 90 {
		usage := tokenUsageView(u, cachePct, w, m.revealProgress())
		derived := tokenDerivedView(m.report, visible, throughput, w, m.revealProgress())
		return splitLines(indentBlock(usage+"\n\n\n"+derived, "  "))
	}
	leftW := max(32, w/2-2)
	rightW := w - leftW - 3
	usage := tokenUsageView(u, cachePct, leftW, m.revealProgress())
	derived := tokenDerivedView(m.report, visible, throughput, max(12, rightW-3), m.revealProgress())
	return splitLines(indentBlock(lipgloss.JoinHorizontal(lipgloss.Top, usage, "  ", verticalRule(derived, rightW)), "  "))
}

func tokenUsageView(u analyzer.TokenUsage, cachePct float64, width int, progress float64) string {
	return sectionLabel("TOKEN USAGE") + "\n\n" + strings.Join([]string{
		dataRow("Input", comma(u.InputTokens), "all rounds", width),
		dataRow("Cached input", comma(u.CachedInputTokens), fmt.Sprintf("%.1f%% hit", cachePct), width),
		dataRow("Output", comma(u.OutputTokens), "includes reasoning", width),
		dataRow("Reasoning", comma(u.ReasoningOutputTokens), "reported usage", width),
	}, "\n") + "\n\n" + ratioMetric("cache reuse", cachePct, width, accent, progress)
}

func tokenDerivedView(r *analyzer.Report, visible int64, throughput string, width int, progress float64) string {
	reasoningPct := float64(0)
	if r.Tokens.OutputTokens > 0 {
		reasoningPct = 100 * float64(r.Tokens.ReasoningOutputTokens) / float64(r.Tokens.OutputTokens)
	}
	return sectionLabel("DERIVED") + "\n\n" + strings.Join([]string{
		dataRow("Estimated visible", comma(visible), "output − reasoning", width),
		dataRow("Throughput", throughput, "visible / stream", width),
		dataRow("Context window", comma(r.Tokens.ContextWindow), "selected model", width),
		dataRow("Model rounds", fmt.Sprint(r.Turn.ModelRounds), "requests", width),
	}, "\n") + "\n\n" + ratioMetric("reasoning share", reasoningPct, width, blue, progress)
}

func ratioMetric(label string, pct float64, width int, color lipgloss.Color, progress float64) string {
	pct = maxFloat(0, minFloat(100, pct))
	value := lipgloss.NewStyle().Foreground(color).Bold(true).Render(fmt.Sprintf("%.1f%%", pct))
	labelView := softSty.Render(label)
	gap := max(1, width-lipgloss.Width(labelView)-lipgloss.Width(value))
	heading := labelView + strings.Repeat(" ", gap) + value
	target := int(float64(width)*pct/100 + 0.5)
	n := int(float64(target)*maxFloat(0, minFloat(1, progress)) + 0.5)
	bar := lipgloss.NewStyle().Foreground(color).Render(strings.Repeat("━", n)) +
		lipgloss.NewStyle().Foreground(subtle).Render(strings.Repeat("─", width-n))
	return heading + "\n" + bar
}

func metricBlock(value, label, note string, width int, color lipgloss.Color) string {
	return lipgloss.NewStyle().Width(width).Render(
		lipgloss.NewStyle().Foreground(color).Bold(true).Render(value) + "\n" +
			lipgloss.NewStyle().Foreground(text).Render(label) + "\n" +
			mutedSty.Render(note),
	)
}

func criticalPathView(t analyzer.TurnSummary, width int, progress float64) string {
	barW := max(8, width-35)
	return sectionLabel("CRITICAL PATH") + "\n\n" + strings.Join([]string{
		criticalRow("model", t.ModelResidualTime, t.Duration, barW, accent, progress),
		criticalRow("tools", t.ToolWallTime, t.Duration, barW, blue, progress),
		criticalRow("output", t.VisibleOutputTime, t.Duration, barW, yellow, progress),
	}, "\n")
}

func criticalRow(label string, d, total time.Duration, barW int, color lipgloss.Color, progress float64) string {
	pct := float64(0)
	if total > 0 {
		pct = 100 * d.Seconds() / total.Seconds()
	}
	name := lipgloss.NewStyle().Width(9).Foreground(text).Render(label)
	duration := lipgloss.NewStyle().Width(11).Align(lipgloss.Right).Foreground(text).Bold(true).Render(dashZero(d))
	percent := lipgloss.NewStyle().Width(6).Align(lipgloss.Right).Foreground(muted).Render(fmt.Sprintf("%.0f%%", pct))
	return name + "  " + duration + "  " + percent + "  " + miniBar(d, total, barW, color, progress)
}

func sidebarView(r *analyzer.Report, width int, progress float64) string {
	t := r.Turn
	contentW := max(12, width-3)
	turnMeta := ""
	if len(r.Turns) > 1 {
		turnMeta = fmt.Sprintf("%d turns", len(r.Turns))
	}
	turnLines := []string{sectionHeading("TURN", turnMeta, contentW)}
	if len(r.Turns) > 1 {
		turnLines = append(turnLines,
			turnSparkline(r.Turns, r.TurnIndex, contentW, progress),
			turnRange(r.Turns, contentW),
			"",
		)
	} else {
		turnLines = append(turnLines, "")
	}
	turnLines = append(turnLines,
		dataRow("Model", r.Thread.Model, "", contentW),
		dataRow("Effort", r.Thread.ReasoningEffort, "", contentW),
		dataRow("Started", t.StartedAt.Format("15:04:05"), "local", contentW),
		dataRow("Rounds", fmt.Sprint(t.ModelRounds), "requests", contentW),
	)
	return strings.Join(turnLines, "\n") + "\n\n" + sectionLabel("TELEMETRY") + "\n\n" + strings.Join([]string{
		dataRow("Events", comma(int64(r.SourceStats.RolloutEvents)), "JSONL", contentW),
		dataRow("Log rows", comma(int64(r.SourceStats.LogRows)), "matched", contentW),
		dataRow("Database", analyzer.Bytes(r.SourceStats.LogDBBytes), "SQLite", contentW),
		dataRow("WAL", analyzer.Bytes(r.SourceStats.LogWALBytes), "", contentW),
	}, "\n")
}

func sectionHeading(label, meta string, width int) string {
	left := sectionLabel(label)
	if meta == "" {
		return left
	}
	right := mutedSty.Render(meta)
	gap := max(1, width-lipgloss.Width(left)-lipgloss.Width(right))
	return left + strings.Repeat(" ", gap) + right
}

func turnSparkline(turns []analyzer.TurnSummary, selected, width int, progress float64) string {
	if len(turns) == 0 || width < 1 {
		return ""
	}
	levels := []rune("▁▂▃▄▅▆▇█")
	maxPoints := min(24, max(1, (width+1)/2))
	selected = max(0, min(len(turns)-1, selected))
	start := max(0, selected-maxPoints/2)
	if start+maxPoints > len(turns) {
		start = max(0, len(turns)-maxPoints)
	}
	end := min(len(turns), start+maxPoints)
	var longest time.Duration
	for _, turn := range turns {
		if turn.Duration > longest {
			longest = turn.Duration
		}
	}
	visible := int(float64(end-start)*maxFloat(0, minFloat(1, progress)) + 0.999)
	points := make([]string, 0, end-start)
	for i := start; i < end; i++ {
		if i-start >= visible {
			points = append(points, lipgloss.NewStyle().Foreground(subtle).Render("·"))
			continue
		}
		level := 0
		if longest > 0 {
			level = int(float64(len(levels)-1) * turns[i].Duration.Seconds() / longest.Seconds())
		}
		style := lipgloss.NewStyle().Foreground(secondary)
		if i == selected {
			style = style.Foreground(accent).Bold(true)
		}
		points = append(points, style.Render(string(levels[level])))
	}
	return strings.Join(points, " ")
}

func turnRange(turns []analyzer.TurnSummary, width int) string {
	if len(turns) == 0 {
		return ""
	}
	shortest, longest := turns[0].Duration, turns[0].Duration
	for _, turn := range turns[1:] {
		if turn.Duration < shortest {
			shortest = turn.Duration
		}
		if turn.Duration > longest {
			longest = turn.Duration
		}
	}
	left := mutedSty.Render("min " + analyzer.HumanDuration(shortest))
	right := mutedSty.Render("max " + analyzer.HumanDuration(longest))
	gap := max(1, width-lipgloss.Width(left)-lipgloss.Width(right))
	return left + strings.Repeat(" ", gap) + right
}

func dataRow(name, value, note string, width int) string {
	width = max(12, width)
	valueW := min(18, max(7, width/3))
	noteW := 0
	noteGap := 0
	if note != "" && width >= 26 {
		noteW = min(12, max(5, width/4))
		noteGap = 2
	}
	nameW := width - valueW - noteW - noteGap - 1
	if nameW < 4 {
		nameW = 4
		valueW = max(4, width-nameW-noteW-noteGap-1)
	}
	nameCell := lipgloss.NewStyle().Width(nameW).Foreground(muted).Render(truncate(name, nameW))
	valueCell := lipgloss.NewStyle().Width(valueW).Align(lipgloss.Right).Foreground(text).Render(truncate(value, valueW))
	if noteW == 0 {
		return nameCell + " " + valueCell
	}
	noteCell := lipgloss.NewStyle().Width(noteW).Foreground(muted).Render(truncate(note, noteW))
	return nameCell + " " + valueCell + "  " + noteCell
}

func verticalRule(content string, width int) string {
	return lipgloss.NewStyle().Width(max(12, width-1)).BorderLeft(true).BorderStyle(lipgloss.NormalBorder()).BorderForeground(subtle).PaddingLeft(2).Render(content)
}

func sectionLabel(s string) string {
	return lipgloss.NewStyle().Foreground(muted).Bold(true).Render(s)
}

func divider(width int) string {
	return lipgloss.NewStyle().Foreground(subtle).Render(strings.Repeat("─", max(1, width)))
}

func miniBar(d, longest time.Duration, width int, color lipgloss.Color, progress float64) string {
	if longest <= 0 {
		return lipgloss.NewStyle().Foreground(subtle).Render(strings.Repeat("─", width))
	}
	target := int(float64(width)*d.Seconds()/longest.Seconds() + 0.5)
	if target > width {
		target = width
	}
	progress = maxFloat(0, minFloat(1, progress))
	n := int(float64(target)*progress + 0.5)
	if d > 0 && progress > 0 && n < 1 {
		n = 1
	}
	if n > width {
		n = width
	}
	return lipgloss.NewStyle().Foreground(color).Render(strings.Repeat("━", n)) + lipgloss.NewStyle().Foreground(subtle).Render(strings.Repeat("─", width-n))
}

func eventDot(kind string) string {
	c := muted
	symbol := "●"
	switch kind {
	case "tool":
		c = accent
	case "reasoning":
		c = blue
	case "output":
		c = yellow
	case "turn":
		symbol = "◆"
	}
	return lipgloss.NewStyle().Foreground(c).Render(symbol)
}

func emptyState(message string) string {
	return "  " + lipgloss.NewStyle().Foreground(muted).Italic(true).Render("— "+message)
}

func hint(key, label string) string {
	return keySty.Render(key) + " " + mutedSty.Render(label)
}

func dashZero(d time.Duration) string {
	if d <= 0 {
		return "—"
	}
	return analyzer.HumanDuration(d)
}

func splitLines(s string) []string { return strings.Split(s, "\n") }

func indentBlock(s, prefix string) string {
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = prefix + lines[i]
	}
	return strings.Join(lines, "\n")
}

func colorKind(k string) string {
	return eventDot(k)
}
func durationOrDash(d time.Duration) string {
	if d <= 0 {
		return "—"
	}
	return analyzer.HumanDuration(d)
}
func detailSuffix(s string) string {
	if s == "" {
		return ""
	}
	return " — " + s
}
func emptyDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
func yesNo(v bool) string {
	if v {
		return "yes"
	}
	return "no"
}
func redText(s string) string    { return lipgloss.NewStyle().Foreground(red).Render(s) }
func yellowText(s string) string { return lipgloss.NewStyle().Foreground(yellow).Render(s) }
func oneLine(s string) string    { return strings.Join(strings.Fields(s), " ") }
func truncate(s string, n int) string {
	if n < 1 {
		return ""
	}
	if runewidth.StringWidth(s) <= n {
		return s
	}
	if n <= 1 {
		return "…"
	}
	return runewidth.Truncate(s, n, "…")
}
func comma(n int64) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func minFloat(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
