package analyzer

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

type rolloutEnvelope struct {
	Timestamp string          `json:"timestamp"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
}

type rolloutPayload struct {
	Type               string          `json:"type"`
	TurnID             string          `json:"turn_id"`
	StartedAt          int64           `json:"started_at"`
	CompletedAt        int64           `json:"completed_at"`
	DurationMS         int64           `json:"duration_ms"`
	TimeToFirstTokenMS int64           `json:"time_to_first_token_ms"`
	CallID             string          `json:"call_id"`
	Name               string          `json:"name"`
	Status             string          `json:"status"`
	Input              string          `json:"input"`
	Arguments          string          `json:"arguments"`
	Output             json.RawMessage `json:"output"`
	Text               string          `json:"text"`
	Message            string          `json:"message"`
	Summary            json.RawMessage `json:"summary"`
	Content            json.RawMessage `json:"content"`
	Role               string          `json:"role"`
	Phase              string          `json:"phase"`
	Info               json.RawMessage `json:"info"`
	Internal           struct {
		TurnID string `json:"turn_id"`
	} `json:"internal_chat_message_metadata_passthrough"`
}

type tokenInfo struct {
	Last struct {
		Input     int64 `json:"input_tokens"`
		Cached    int64 `json:"cached_input_tokens"`
		Output    int64 `json:"output_tokens"`
		Reasoning int64 `json:"reasoning_output_tokens"`
		Total     int64 `json:"total_tokens"`
	} `json:"last_token_usage"`
	Context int64 `json:"model_context_window"`
}

type rolloutData struct {
	Turns        map[string]*TurnSummary
	TurnOrder    []string
	Timeline     []TimelineEvent
	Tools        map[string]*ToolCall
	TokensByTurn map[string]TokenUsage
	Events       int
}

func parseRollout(path string) (*rolloutData, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := &rolloutData{Turns: map[string]*TurnSummary{}, Tools: map[string]*ToolCall{}, TokensByTurn: map[string]TokenUsage{}}
	activeTurn := ""
	seenReasoning := map[string]bool{}
	appendReasoning := func(at time.Time, turnID, content string) {
		content = strings.TrimSpace(content)
		if content == "" {
			return
		}
		key := turnID + "\x00" + content
		if seenReasoning[key] {
			return
		}
		seenReasoning[key] = true
		r.Timeline = append(r.Timeline, TimelineEvent{
			At: at, Kind: "reasoning", Name: "Reasoning summary",
			Detail: firstContentLine(content), Content: content,
		})
	}
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 32*1024*1024)
	for scanner.Scan() {
		var env rolloutEnvelope
		if err := json.Unmarshal(scanner.Bytes(), &env); err != nil {
			continue
		}
		r.Events++
		at, _ := time.Parse(time.RFC3339Nano, env.Timestamp)
		var p rolloutPayload
		_ = json.Unmarshal(env.Payload, &p)
		turnID := p.TurnID
		if turnID == "" {
			turnID = p.Internal.TurnID
		}
		if turnID == "" {
			turnID = activeTurn
		}
		switch p.Type {
		case "task_started":
			activeTurn = p.TurnID
			t := &TurnSummary{ID: p.TurnID, StartedAt: at}
			if t.StartedAt.IsZero() && p.StartedAt > 0 {
				t.StartedAt = time.Unix(p.StartedAt, 0)
			}
			r.Turns[p.TurnID] = t
			r.TurnOrder = append(r.TurnOrder, p.TurnID)
			r.Timeline = append(r.Timeline, TimelineEvent{At: at, Kind: "turn", Name: "Turn started", Detail: shortID(p.TurnID)})
		case "task_complete":
			t := ensureTurn(r, p.TurnID)
			t.CompletedAt = at
			if t.CompletedAt.IsZero() && p.CompletedAt > 0 {
				t.CompletedAt = time.Unix(p.CompletedAt, 0)
			}
			t.Duration = time.Duration(p.DurationMS) * time.Millisecond
			t.TimeToFirstToken = time.Duration(p.TimeToFirstTokenMS) * time.Millisecond
			r.Timeline = append(r.Timeline, TimelineEvent{At: at, Kind: "turn", Name: "Turn completed", Duration: t.Duration})
		case "custom_tool_call", "function_call":
			input := firstNonEmpty(p.Input, p.Arguments)
			t := &ToolCall{CallID: p.CallID, TurnID: turnID, Name: p.Name, Input: input, StartedAt: at, Success: p.Status != "failed"}
			r.Tools[p.CallID] = t
			r.Timeline = append(r.Timeline, TimelineEvent{At: at, Kind: "tool", Name: p.Name, Detail: "started", CallID: p.CallID})
		case "custom_tool_call_output", "function_call_output":
			t := r.Tools[p.CallID]
			if t == nil {
				t = &ToolCall{CallID: p.CallID, TurnID: turnID, Success: true}
				r.Tools[p.CallID] = t
			}
			t.Output, t.OutputBytes, t.OutputTruncated = outputPreview(p.Output)
			t.FinishedAt = at
			if t.Duration == 0 && !t.StartedAt.IsZero() {
				t.Duration = at.Sub(t.StartedAt)
			}
		case "token_count":
			var info tokenInfo
			if json.Unmarshal(p.Info, &info) == nil {
				u := r.TokensByTurn[turnID]
				u.InputTokens += info.Last.Input
				u.CachedInputTokens += info.Last.Cached
				u.OutputTokens += info.Last.Output
				u.ReasoningOutputTokens += info.Last.Reasoning
				u.TotalTokens += info.Last.Total
				u.ContextWindow = info.Context
				r.TokensByTurn[turnID] = u
			}
		case "agent_reasoning":
			appendReasoning(at, turnID, p.Text)
		case "reasoning":
			content := lastTextPart(p.Summary)
			if content == "" {
				content = textFromPayload(p.Content)
			}
			appendReasoning(at, turnID, content)
		case "agent_message":
			content := firstNonEmpty(p.Message, textFromPayload(p.Content))
			r.Timeline = append(r.Timeline, TimelineEvent{At: at, Kind: "output", Name: "Agent message", Detail: p.Phase, Content: content})
		case "user_message":
			content := firstNonEmpty(p.Message, textFromPayload(p.Content))
			r.Timeline = append(r.Timeline, TimelineEvent{At: at, Kind: "input", Name: "User prompt", Content: content})
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan rollout: %w", err)
	}
	return r, nil
}

const toolOutputPreviewLimit = 64 * 1024

type rolloutContentPart struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func outputPreview(raw json.RawMessage) (string, int, bool) {
	text := textFromPayload(raw)
	total := len(text)
	if total <= toolOutputPreviewLimit {
		return text, total, false
	}
	return truncateUTF8Bytes(text, toolOutputPreviewLimit), total, true
}

func textFromPayload(raw json.RawMessage) string {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return ""
	}
	var plain string
	if json.Unmarshal(raw, &plain) == nil {
		return plain
	}
	var parts []rolloutContentPart
	if json.Unmarshal(raw, &parts) == nil {
		var out strings.Builder
		lastEndedNewline := true
		for _, part := range parts {
			if part.Text == "" {
				continue
			}
			if out.Len() > 0 && !lastEndedNewline {
				out.WriteByte('\n')
			}
			out.WriteString(part.Text)
			lastEndedNewline = strings.HasSuffix(part.Text, "\n")
		}
		if out.Len() > 0 {
			return out.String()
		}
	}
	var pretty bytes.Buffer
	if json.Indent(&pretty, raw, "", "  ") == nil {
		return pretty.String()
	}
	return string(raw)
}

func lastTextPart(raw json.RawMessage) string {
	var parts []rolloutContentPart
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}
	for i := len(parts) - 1; i >= 0; i-- {
		if text := strings.TrimSpace(parts[i].Text); text != "" {
			return text
		}
	}
	return ""
}

func firstContentLine(content string) string {
	content = strings.TrimSpace(strings.ReplaceAll(content, "\r", ""))
	if index := strings.IndexByte(content, '\n'); index >= 0 {
		return content[:index]
	}
	return content
}

func truncateUTF8Bytes(value string, limit int) string {
	if limit <= 0 || len(value) <= limit {
		return value
	}
	end := limit
	for end > 0 && !utf8.ValidString(value[:end]) {
		end--
	}
	return value[:end]
}

func ensureTurn(r *rolloutData, id string) *TurnSummary {
	if t := r.Turns[id]; t != nil {
		return t
	}
	t := &TurnSummary{ID: id}
	r.Turns[id] = t
	r.TurnOrder = append(r.TurnOrder, id)
	return t
}

var skillFileRE = regexp.MustCompile(`(?:^|/)([^/\s"']+)/(?:SKILL\.md|scripts/)`)

func skillFromInput(input string) string {
	input = strings.ReplaceAll(input, `\/`, "/")
	m := skillFileRE.FindStringSubmatch(input)
	if len(m) == 2 {
		return m[1]
	}
	return ""
}

func shortID(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return s
}

func sortedTools(m map[string]*ToolCall) []ToolCall {
	out := make([]ToolCall, 0, len(m))
	for _, t := range m {
		out = append(out, *t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartedAt.Before(out[j].StartedAt) })
	return out
}
