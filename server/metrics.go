package server

import (
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"time"
)

var serverStartTime = time.Now()

// metricsHandler serves Prometheus-compatible metrics text exposition (FR-11 / T3.3).
func (s *Server) metricsHandler(w http.ResponseWriter, r *http.Request) {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	uptime := time.Since(serverStartTime).Seconds()
	goroutines := runtime.NumGoroutine()
	numCPU := runtime.NumCPU()

	activeTasks := 0
	totalTasks := 0
	if s.m != nil {
		tasks := s.m.List()
		totalTasks = len(tasks)
		for _, t := range tasks {
			if t == nil {
				continue
			}
			st := t.lifecycleSnapshot()
			if st.Status == "running" {
				activeTasks++
			}
		}
	}

	var sb strings.Builder

	// Uptime
	sb.WriteString("# HELP virusai_uptime_seconds Total seconds since VirusAI engine started.\n")
	sb.WriteString("# TYPE virusai_uptime_seconds gauge\n")
	fmt.Fprintf(&sb, "virusai_uptime_seconds %.2f\n", uptime)

	// Goroutines & CPU
	sb.WriteString("# HELP virusai_goroutines Number of running goroutines.\n")
	sb.WriteString("# TYPE virusai_goroutines gauge\n")
	fmt.Fprintf(&sb, "virusai_goroutines %d\n", goroutines)

	sb.WriteString("# HELP virusai_cpus Number of logical CPU cores available.\n")
	sb.WriteString("# TYPE virusai_cpus gauge\n")
	fmt.Fprintf(&sb, "virusai_cpus %d\n", numCPU)

	// Memory stats
	sb.WriteString("# HELP virusai_memory_alloc_bytes Bytes of allocated heap objects.\n")
	sb.WriteString("# TYPE virusai_memory_alloc_bytes gauge\n")
	fmt.Fprintf(&sb, "virusai_memory_alloc_bytes %d\n", m.Alloc)

	sb.WriteString("# HELP virusai_memory_sys_bytes Total bytes of memory obtained from the OS.\n")
	sb.WriteString("# TYPE virusai_memory_sys_bytes gauge\n")
	fmt.Fprintf(&sb, "virusai_memory_sys_bytes %d\n", m.Sys)

	sb.WriteString("# HELP virusai_memory_heap_inuse_bytes Bytes in in-use spans.\n")
	sb.WriteString("# TYPE virusai_memory_heap_inuse_bytes gauge\n")
	fmt.Fprintf(&sb, "virusai_memory_heap_inuse_bytes %d\n", m.HeapInuse)

	sb.WriteString("# HELP virusai_gc_cycles_total Total number of completed GC cycles.\n")
	sb.WriteString("# TYPE virusai_gc_cycles_total counter\n")
	fmt.Fprintf(&sb, "virusai_gc_cycles_total %d\n", m.NumGC)

	// Task metrics
	sb.WriteString("# HELP virusai_tasks_active Number of tasks currently running.\n")
	sb.WriteString("# TYPE virusai_tasks_active gauge\n")
	fmt.Fprintf(&sb, "virusai_tasks_active %d\n", activeTasks)

	sb.WriteString("# HELP virusai_tasks_total Total registered tasks.\n")
	sb.WriteString("# TYPE virusai_tasks_total gauge\n")
	fmt.Fprintf(&sb, "virusai_tasks_total %d\n", totalTasks)

	// Build metadata
	sb.WriteString("# HELP virusai_build_info Build and version metadata.\n")
	sb.WriteString("# TYPE virusai_build_info gauge\n")
	fmt.Fprintf(&sb, "virusai_build_info{version=%q} 1\n", BuildVersion)

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(sb.String()))
}
