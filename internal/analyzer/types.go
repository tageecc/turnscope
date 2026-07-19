package analyzer

import "time"

type Thread struct {
	ID              string
	Title           string
	CWD             string
	RolloutPath     string
	Model           string
	ReasoningEffort string
	CLI             string
	CreatedAt       time.Time
	UpdatedAt       time.Time
	TokensUsed      int64
}

type Report struct {
	Thread      Thread
	Turn        TurnSummary
	TurnIndex   int
	Turns       []TurnSummary
	Timeline    []TimelineEvent
	Tools       []ToolCall
	Skills      []SkillStat
	MCPServers  []MCPServerStat
	Tokens      TokenUsage
	Warnings    []string
	SourceStats SourceStats
}

type TurnSummary struct {
	ID                 string
	StartedAt          time.Time
	CompletedAt        time.Time
	Duration           time.Duration
	TimeToFirstToken   time.Duration
	TimeToVisibleText  time.Duration
	VisibleOutputTime  time.Duration
	ToolWallTime       time.Duration
	ToolCumulativeTime time.Duration
	ModelResidualTime  time.Duration
	ToolCount          int
	ModelRounds        int
	RetryCount         int
}

type TimelineEvent struct {
	At       time.Time
	End      time.Time
	Kind     string
	Name     string
	Detail   string
	Content  string
	Duration time.Duration
	CallID   string
}

type ToolCall struct {
	CallID                string
	TurnID                string
	Name                  string
	Source                string
	Input                 string
	Output                string
	OutputBytes           int
	OutputTruncated       bool
	StartedAt             time.Time
	FinishedAt            time.Time
	Duration              time.Duration
	DispatchDuration      time.Duration
	HandlerDuration       time.Duration
	Success               bool
	Skill                 string
	AttributionConfidence string
	MCPServer             string
}

type SkillStat struct {
	Name            string
	Calls           int
	ToolTime        time.Duration
	WallTime        time.Duration
	FirstAt         time.Time
	LastAt          time.Time
	DirectMatches   int
	InferredMatches int
}

type MCPServerStat struct {
	Name            string
	ToolCount       int
	Cached          bool
	StartupComplete bool
	ListDuration    time.Duration
	Calls           int
	CallTime        time.Duration
}

type TokenUsage struct {
	InputTokens           int64
	CachedInputTokens     int64
	OutputTokens          int64
	ReasoningOutputTokens int64
	TotalTokens           int64
	ContextWindow         int64
}

type SourceStats struct {
	RolloutEvents int
	LogRows       int
	LogDBBytes    int64
	LogWALBytes   int64
}
