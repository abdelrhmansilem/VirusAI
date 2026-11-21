package context

import (
	"time"
)

// ArtifactType represents the category of a documentation artifact.
type ArtifactType string

const (
	ArtifactTypePRD          ArtifactType = "PRD"
	ArtifactTypeREADME       ArtifactType = "README"
	ArtifactTypeSpec         ArtifactType = "Spec"
	ArtifactTypeSkill        ArtifactType = "Skill"
	ArtifactTypeArchitecture ArtifactType = "Architecture"
)

// ArtifactMetadata contains metadata about a loaded documentation file.
type ArtifactMetadata struct {
	Path         string        // Absolute file path
	Type         ArtifactType  // Type of documentation artifact
	Size         int64         // File size in bytes
	ModTime      time.Time     // Last modification timestamp
	HeadingCount int           // Number of headings parsed
	LoadDuration time.Duration // Time taken to parse this file
}

// HeadingContent represents a markdown heading and its associated content.
type HeadingContent struct {
	Level      int       // 1-4 for H1-H4
	Title      string    // Heading text
	Content    string    // Full content under heading until next heading
	SourceFile string    // Which artifact this came from
	LineNumber int       // Starting line in source file
	ModTime    time.Time // Source file modification time
}

// GlossaryEntry represents a term definition from project documentation.
type GlossaryEntry struct {
	Term            string    // Canonical term (preserves casing)
	Definition      string    // Full definition text
	SourceFile      string    // Which spec document defined this
	ModTime         time.Time // Source file modification time (for conflict resolution)
	ConflictSources []string  // Other files defining same term (logged warning)
}

// DiagramContent represents an ASCII art diagram from documentation.
type DiagramContent struct {
	Name       string // Diagram identifier (from preceding heading)
	AsciiArt   string // Exact whitespace-preserved diagram
	LineCount  int    // Number of lines in diagram
	SourceFile string // PRD.md, README.md, etc.
}

// ComponentSpec represents a system component's architecture details.
type ComponentSpec struct {
	Name        string       // Component identifier (e.g., "Core Engine")
	Description string       // Brief component description
	Upstream    []Dependency // Components this depends on
	Downstream  []Dependency // Components depending on this
	Ports       []PortSpec   // Network ports exposed
	Protocols   []string     // Communication protocols (REST, WebSocket, IPC)
	SourceFile  string       // Where this spec was extracted from
}

// Dependency represents a component dependency relationship.
type Dependency struct {
	ComponentName string // Target component name
	Protocol      string // How they communicate (REST, WS, IPC)
	Description   string // Nature of dependency
}

// PortSpec represents a network port assignment.
type PortSpec struct {
	Port        int    // Port number (8790, 8791, 8792)
	Protocol    string // HTTP, PostgreSQL, HTTPS
	Service     string // Human-readable service name
	Description string // Purpose of this port
}

// PolicyGuide represents security policy guidance.
type PolicyGuide struct {
	Topic       string   // "scope gate", "SSRF", "encryption"
	Principle   string   // Core security principle
	Enforcement string   // How it's enforced technically
	Examples    []string // Code examples or scenarios
	SourceFile  string   // PRD.md typically
}

// SkillMetadata represents metadata about an offensive security skill.
type SkillMetadata struct {
	Name         string   // Skill identifier (directory name)
	Description  string   // What the skill does
	EntryPoint   string   // Main script path
	Dependencies []string // External tool requirements
	Examples     []string // Usage examples
	SourcePath   string   // skills/{name}/README.md
}

// SearchLocation represents a search result location.
type SearchLocation struct {
	File      string  // Source file path
	Heading   string  // Heading containing keyword
	Relevance float64 // TF-IDF relevance score
	Snippet   string  // Context snippet (150 chars)
}

// SearchResult represents a documentation search result.
type SearchResult struct {
	File      string  // Source file path
	Heading   string  // Heading containing match
	Snippet   string  // Context snippet
	Relevance float64 // Relevance score (0.0-1.0)
}

// ValidationError represents a non-fatal parsing warning.
type ValidationError struct {
	File    string // Source file path
	Line    int    // Line number where error occurred
	Message string // Error description
}

// ChangeSummary represents the result of a context reload operation.
type ChangeSummary struct {
	OldVersion       string        // Previous index version
	NewVersion       string        // New index version
	ReloadDuration   time.Duration // Time taken to reload
	ArtifactsChanged int           // Number of changed files
	AddedSections    []string      // New headings/sections
	ModifiedSections []string      // Changed headings/sections
	DeletedSections  []string      // Removed headings/sections
	GlossaryChanges  map[string]GlossaryChange
}

// GlossaryChange represents a change to a glossary term.
type GlossaryChange struct {
	Term       string // Term name
	OldDef     string // Previous definition
	NewDef     string // New definition
	ChangeType string // "added", "modified", "deleted"
}

// SnapshotDiff represents differences between two context snapshots.
type SnapshotDiff struct {
	Snapshot1ID      string
	Snapshot2ID      string
	AddedSections    []string
	ModifiedSections []string
	DeletedSections  []string
	GlossaryChanges  map[string]GlossaryChange
}

// ConsistencyStatus represents the consistency state of an agent's context.
type ConsistencyStatus struct {
	Consistent        bool     // Whether context is fully consistent
	OutOfSyncFiles    []string // Files not yet updated
	LastSyncTimestamp time.Time
}

// AgentSessionInfo contains information about an active agent session.
type AgentSessionInfo struct {
	AgentID       string    // UUID v4 identifier
	InitTime      time.Time // Session start timestamp
	LastActivity  time.Time // Most recent query or action
	QueryCount    int64     // Total queries executed
	CacheHits     int64     // Queries served from cache
	CacheMisses   int64     // Queries requiring computation
	SnapshotCount int       // Number of snapshots held
	UserAgent     string    // Agent identifier string
	InitialIndex  string    // Context index version at session start
}

// SessionStats contains aggregate statistics about all agent sessions.
type SessionStats struct {
	ActiveAgents    int       // Currently active agents
	PeakConcurrent  int       // Historical peak concurrent agents
	TotalSessions   int64     // Total sessions ever started
	TotalQueries    int64     // Total queries across all agents
	AverageCacheHit float64   // Average cache hit rate (0.0-1.0)
	LastReloadTime  time.Time // When context was last reloaded
	CurrentIndexVer string    // Current context index version
}

// PerformanceReport contains performance metrics for the context system.
type PerformanceReport struct {
	QueryLatencyP50   time.Duration // Median query latency
	QueryLatencyP95   time.Duration // 95th percentile query latency
	QueryLatencyP99   time.Duration // 99th percentile query latency
	CacheHitRate      float64       // Overall cache hit rate (0.0-1.0)
	ConcurrentQueries int           // Current concurrent queries
	MemoryUsageBytes  int64         // Total memory usage
}

// ValidationReport contains the results of round-trip validation.
type ValidationReport struct {
	Success        bool              // Whether validation passed
	Discrepancies  []ValidationError // List of discrepancies found
	TestedFiles    int               // Number of files validated
	TestedHeadings int               // Number of headings validated
}
