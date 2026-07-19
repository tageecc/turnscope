package analyzer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIntervalUnion(t *testing.T) {
	base := time.Unix(100, 0)
	got := intervalUnion([][2]time.Time{
		{base, base.Add(10 * time.Second)},
		{base.Add(5 * time.Second), base.Add(15 * time.Second)},
		{base.Add(20 * time.Second), base.Add(23 * time.Second)},
	})
	if got != 18*time.Second {
		t.Fatalf("interval union = %s, want 18s", got)
	}
}

func TestSkillFromInput(t *testing.T) {
	cases := map[string]string{
		`cat /Users/a/.codex/skills/.system/openai-docs/SKILL.md`:           "openai-docs",
		`node /Users/a/.codex/skills/.system/openai-docs/scripts/fetch.mjs`: "openai-docs",
		`{"cmd":"pwd"}`: "",
	}
	for input, want := range cases {
		if got := skillFromInput(input); got != want {
			t.Errorf("skillFromInput(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestParseFields(t *testing.T) {
	f := parseFields(`tool_name=exec tool_source="direct" total_duration_ms=9155 execution_started=true`)
	if f["tool_name"] != "exec" || f["tool_source"] != "direct" || intField(f, "total_duration_ms") != 9155 || !boolField(f, "execution_started") {
		t.Fatalf("unexpected parsed fields: %#v", f)
	}
}

func TestParseRolloutCapturesInspectorContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rollout.jsonl")
	lines := []string{
		`{"timestamp":"2026-07-19T12:00:00Z","type":"event_msg","payload":{"type":"task_started","turn_id":"turn-1"}}`,
		`{"timestamp":"2026-07-19T12:00:01Z","type":"event_msg","payload":{"type":"agent_reasoning","text":"Inspect the response schema"}}`,
		`{"timestamp":"2026-07-19T12:00:01.001Z","type":"response_item","payload":{"type":"reasoning","summary":[{"type":"summary_text","text":"Inspect the response schema"}]}}`,
		`{"timestamp":"2026-07-19T12:00:02Z","type":"response_item","payload":{"type":"custom_tool_call","call_id":"call-1","name":"exec","input":"{\"cmd\":\"pwd\"}","status":"completed","internal_chat_message_metadata_passthrough":{"turn_id":"turn-1"}}}`,
		`{"timestamp":"2026-07-19T12:00:03Z","type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"call-1","output":[{"type":"input_text","text":"Script completed\n"},{"type":"input_text","text":"/tmp"}],"internal_chat_message_metadata_passthrough":{"turn_id":"turn-1"}}}`,
		`{"timestamp":"2026-07-19T12:00:04Z","type":"event_msg","payload":{"type":"agent_message","phase":"final_answer","message":"Finished"}}`,
		`{"timestamp":"2026-07-19T12:00:05Z","type":"event_msg","payload":{"type":"task_complete","turn_id":"turn-1","duration_ms":5000}}`,
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := parseRollout(path)
	if err != nil {
		t.Fatal(err)
	}
	tool := r.Tools["call-1"]
	if tool == nil || tool.Input != `{"cmd":"pwd"}` || tool.Output != "Script completed\n/tmp" {
		t.Fatalf("unexpected captured tool: %#v", tool)
	}
	if tool.OutputBytes != len(tool.Output) || tool.OutputTruncated {
		t.Fatalf("unexpected output metadata: bytes=%d truncated=%v", tool.OutputBytes, tool.OutputTruncated)
	}
	var reasoning, messages int
	for _, event := range r.Timeline {
		switch event.Kind {
		case "reasoning":
			reasoning++
			if event.Content != "Inspect the response schema" {
				t.Fatalf("reasoning content = %q", event.Content)
			}
		case "output":
			messages++
			if event.Content != "Finished" {
				t.Fatalf("message content = %q", event.Content)
			}
		}
	}
	if reasoning != 1 || messages != 1 {
		t.Fatalf("timeline content counts: reasoning=%d messages=%d", reasoning, messages)
	}
}

func TestOutputPreviewCapsLargeUTF8Payload(t *testing.T) {
	content := strings.Repeat("界", toolOutputPreviewLimit)
	raw, err := json.Marshal(content)
	if err != nil {
		t.Fatal(err)
	}
	preview, total, truncated := outputPreview(raw)
	if !truncated || total != len(content) || len(preview) > toolOutputPreviewLimit || !strings.HasPrefix(content, preview) {
		t.Fatalf("preview metadata = len:%d total:%d truncated:%v", len(preview), total, truncated)
	}
}
