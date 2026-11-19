package context

import (
	"testing"
	"time"
)

// TestHelper provides common testing utilities for the context package.
type TestHelper struct {
	t *testing.T
}

// NewTestHelper creates a new test helper.
func NewTestHelper(t *testing.T) *TestHelper {
	return &TestHelper{t: t}
}

// AssertNoError fails the test if err is not nil.
func (th *TestHelper) AssertNoError(err error, msgAndArgs ...interface{}) {
	th.t.Helper()
	if err != nil {
		if len(msgAndArgs) > 0 {
			th.t.Fatalf("%v: %v", msgAndArgs[0], err)
		} else {
			th.t.Fatalf("Unexpected error: %v", err)
		}
	}
}

// AssertError fails the test if err is nil.
func (th *TestHelper) AssertError(err error, msgAndArgs ...interface{}) {
	th.t.Helper()
	if err == nil {
		if len(msgAndArgs) > 0 {
			th.t.Fatalf("%v: expected error but got nil", msgAndArgs[0])
		} else {
			th.t.Fatal("Expected error but got nil")
		}
	}
}

// AssertEqual fails the test if expected != actual.
func (th *TestHelper) AssertEqual(expected, actual interface{}, msgAndArgs ...interface{}) {
	th.t.Helper()
	if expected != actual {
		if len(msgAndArgs) > 0 {
			th.t.Fatalf("%v: expected %v, got %v", msgAndArgs[0], expected, actual)
		} else {
			th.t.Fatalf("Expected %v, got %v", expected, actual)
		}
	}
}

// AssertNotEqual fails the test if expected == actual.
func (th *TestHelper) AssertNotEqual(expected, actual interface{}, msgAndArgs ...interface{}) {
	th.t.Helper()
	if expected == actual {
		if len(msgAndArgs) > 0 {
			th.t.Fatalf("%v: expected values to differ, both are %v", msgAndArgs[0], expected)
		} else {
			th.t.Fatalf("Expected values to differ, both are %v", expected)
		}
	}
}

// AssertTrue fails the test if condition is false.
func (th *TestHelper) AssertTrue(condition bool, msgAndArgs ...interface{}) {
	th.t.Helper()
	if !condition {
		if len(msgAndArgs) > 0 {
			th.t.Fatalf("%v: condition was false", msgAndArgs[0])
		} else {
			th.t.Fatal("Condition was false")
		}
	}
}

// AssertFalse fails the test if condition is true.
func (th *TestHelper) AssertFalse(condition bool, msgAndArgs ...interface{}) {
	th.t.Helper()
	if condition {
		if len(msgAndArgs) > 0 {
			th.t.Fatalf("%v: condition was true", msgAndArgs[0])
		} else {
			th.t.Fatal("Condition was true")
		}
	}
}

// AssertContains fails the test if haystack does not contain needle.
func (th *TestHelper) AssertContains(haystack, needle string, msgAndArgs ...interface{}) {
	th.t.Helper()
	if len(haystack) < len(needle) {
		th.t.Fatalf("Haystack shorter than needle: %d < %d", len(haystack), len(needle))
	}
	found := false
	for i := 0; i <= len(haystack)-len(needle); i++ {
		if haystack[i:i+len(needle)] == needle {
			found = true
			break
		}
	}
	if !found {
		if len(msgAndArgs) > 0 {
			th.t.Fatalf("%v: '%s' not found in '%s'", msgAndArgs[0], needle, haystack)
		} else {
			th.t.Fatalf("'%s' not found in '%s'", needle, haystack)
		}
	}
}

// AssertLen fails the test if the slice/map/string does not have the expected length.
func (th *TestHelper) AssertLen(collection interface{}, expectedLen int, msgAndArgs ...interface{}) {
	th.t.Helper()
	var actualLen int
	
	switch v := collection.(type) {
	case string:
		actualLen = len(v)
	case []interface{}:
		actualLen = len(v)
	case map[string]interface{}:
		actualLen = len(v)
	default:
		th.t.Fatalf("AssertLen: unsupported type %T", collection)
		return
	}
	
	if actualLen != expectedLen {
		if len(msgAndArgs) > 0 {
			th.t.Fatalf("%v: expected length %d, got %d", msgAndArgs[0], expectedLen, actualLen)
		} else {
			th.t.Fatalf("Expected length %d, got %d", expectedLen, actualLen)
		}
	}
}

// AssertTimeBefore fails if t1 is not before t2.
func (th *TestHelper) AssertTimeBefore(t1, t2 time.Time, msgAndArgs ...interface{}) {
	th.t.Helper()
	if !t1.Before(t2) {
		if len(msgAndArgs) > 0 {
			th.t.Fatalf("%v: expected %v before %v", msgAndArgs[0], t1, t2)
		} else {
			th.t.Fatalf("Expected %v before %v", t1, t2)
		}
	}
}

// MeasureLatency measures the execution time of a function.
func MeasureLatency(fn func()) time.Duration {
	start := time.Now()
	fn()
	return time.Since(start)
}

// AssertLatency fails if the function takes longer than maxDuration.
func (th *TestHelper) AssertLatency(fn func(), maxDuration time.Duration, msgAndArgs ...interface{}) {
	th.t.Helper()
	duration := MeasureLatency(fn)
	if duration > maxDuration {
		if len(msgAndArgs) > 0 {
			th.t.Fatalf("%v: function took %v, max allowed %v", msgAndArgs[0], duration, maxDuration)
		} else {
			th.t.Fatalf("Function took %v, max allowed %v", duration, maxDuration)
		}
	}
}

// RunConcurrent runs fn concurrently with n goroutines for testing concurrent access.
func RunConcurrent(n int, fn func(workerID int)) {
	done := make(chan bool, n)
	for i := 0; i < n; i++ {
		go func(id int) {
			fn(id)
			done <- true
		}(i)
	}
	for i := 0; i < n; i++ {
		<-done
	}
}

// CreateTestArtifactMetadata creates a sample ArtifactMetadata for testing.
func CreateTestArtifactMetadata(path string, artifactType ArtifactType) ArtifactMetadata {
	return ArtifactMetadata{
		Path:         path,
		Type:         artifactType,
		Size:         1024,
		ModTime:      time.Now(),
		HeadingCount: 5,
		LoadDuration: 10 * time.Millisecond,
	}
}

// CreateTestHeadingContent creates a sample HeadingContent for testing.
func CreateTestHeadingContent(level int, title, content string) HeadingContent {
	return HeadingContent{
		Level:      level,
		Title:      title,
		Content:    content,
		SourceFile: "test.md",
		LineNumber: 1,
		ModTime:    time.Now(),
	}
}

// CreateTestGlossaryEntry creates a sample GlossaryEntry for testing.
func CreateTestGlossaryEntry(term, definition string) GlossaryEntry {
	return GlossaryEntry{
		Term:            term,
		Definition:      definition,
		SourceFile:      "requirements.md",
		ModTime:         time.Now(),
		ConflictSources: []string{},
	}
}

// CreateTestComponentSpec creates a sample ComponentSpec for testing.
func CreateTestComponentSpec(name, description string) ComponentSpec {
	return ComponentSpec{
		Name:        name,
		Description: description,
		Upstream:    []Dependency{},
		Downstream:  []Dependency{},
		Ports:       []PortSpec{},
		Protocols:   []string{"REST", "WebSocket"},
		SourceFile:  "PRD.md",
	}
}
