package testdata

import (
	"time"
)

// MockFileSystem provides an in-memory filesystem implementation for testing
// the Context Loader without real file I/O.
type MockFileSystem struct {
	files map[string]*MockFile
}

// MockFile represents a single file in the mock filesystem.
type MockFile struct {
	Path     string
	Content  string
	Size     int64
	ModTime  time.Time
	ReadErr  error // Simulate read errors
	Readable bool  // Simulate permission errors
}

// NewMockFileSystem creates a new in-memory filesystem for testing.
func NewMockFileSystem() *MockFileSystem {
	return &MockFileSystem{
		files: make(map[string]*MockFile),
	}
}

// AddFile adds a file to the mock filesystem.
func (mfs *MockFileSystem) AddFile(path, content string) {
	mfs.files[path] = &MockFile{
		Path:     path,
		Content:  content,
		Size:     int64(len(content)),
		ModTime:  time.Now(),
		Readable: true,
	}
}

// AddFileWithError adds a file that will return an error when read.
func (mfs *MockFileSystem) AddFileWithError(path string, readErr error) {
	mfs.files[path] = &MockFile{
		Path:     path,
		Content:  "",
		Size:     0,
		ModTime:  time.Now(),
		ReadErr:  readErr,
		Readable: true,
	}
}

// AddUnreadableFile adds a file with permission errors.
func (mfs *MockFileSystem) AddUnreadableFile(path string) {
	mfs.files[path] = &MockFile{
		Path:     path,
		Content:  "",
		Size:     0,
		ModTime:  time.Now(),
		Readable: false,
	}
}

// ReadFile reads a file from the mock filesystem.
func (mfs *MockFileSystem) ReadFile(path string) (string, error) {
	file, exists := mfs.files[path]
	if !exists {
		return "", &MockFileNotFoundError{Path: path}
	}
	
	if !file.Readable {
		return "", &MockPermissionError{Path: path}
	}
	
	if file.ReadErr != nil {
		return "", file.ReadErr
	}
	
	return file.Content, nil
}

// ListFiles returns all file paths in a directory.
func (mfs *MockFileSystem) ListFiles(dir string) []string {
	var files []string
	for path := range mfs.files {
		// Simple prefix matching for directory listing
		if len(path) > len(dir) && path[:len(dir)] == dir {
			files = append(files, path)
		}
	}
	return files
}

// Stat returns file metadata.
func (mfs *MockFileSystem) Stat(path string) (*MockFile, error) {
	file, exists := mfs.files[path]
	if !exists {
		return nil, &MockFileNotFoundError{Path: path}
	}
	return file, nil
}

// MockFileNotFoundError simulates file not found errors.
type MockFileNotFoundError struct {
	Path string
}

func (e *MockFileNotFoundError) Error() string {
	return "mock file not found: " + e.Path
}

// MockPermissionError simulates permission denied errors.
type MockPermissionError struct {
	Path string
}

func (e *MockPermissionError) Error() string {
	return "mock permission denied: " + e.Path
}

// MockEventBus provides a test implementation of the event bus for
// verifying change notification delivery without real goroutines.
type MockEventBus struct {
	Published []MockChangeNotification
}

// MockChangeNotification represents a change notification for testing.
type MockChangeNotification struct {
	EventType  string
	AgentID    string
	FilePath   string
	Timestamp  time.Time
	OldVersion string
	NewVersion string
}

// NewMockEventBus creates a new mock event bus.
func NewMockEventBus() *MockEventBus {
	return &MockEventBus{
		Published: make([]MockChangeNotification, 0),
	}
}

// Publish records a notification for test verification.
func (meb *MockEventBus) Publish(notification MockChangeNotification) {
	meb.Published = append(meb.Published, notification)
}

// GetPublishedCount returns the number of notifications published.
func (meb *MockEventBus) GetPublishedCount() int {
	return len(meb.Published)
}

// Reset clears all published notifications.
func (meb *MockEventBus) Reset() {
	meb.Published = make([]MockChangeNotification, 0)
}

// CreateTestWorkspace creates a complete mock workspace for testing
// with realistic documentation structure.
func CreateTestWorkspace() *MockFileSystem {
	mfs := NewMockFileSystem()
	
	// Add PRD.md
	mfs.AddFile("PRD.md", `# Test PRD
## System Architecture
Core system components.
## Network Ports
Port assignments.
`)
	
	// Add README.md
	mfs.AddFile("README.md", `# Test README
## Overview
Project overview.
`)
	
	// Add spec documents
	mfs.AddFile(".kiro/specs/feature-001/requirements.md", `# Requirements
## Glossary
- **Term1**: Definition 1
`)
	
	return mfs
}
