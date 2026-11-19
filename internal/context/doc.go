// Package context provides high-performance, lock-free concurrent access to
// VirusAI project documentation for AI agents.
//
// The context system loads documentation artifacts (PRD.md, README.md, spec documents)
// during agent initialization and provides queryable, immutable indexes with sub-10ms
// latency supporting 50+ concurrent agents.
//
// Key Components:
//   - loader: Filesystem scanning and markdown parsing
//   - index: Immutable data structures for documentation content
//   - query: Lock-free query interface for agents
//   - events: Change notification event bus
//   - session: Agent session lifecycle management
//   - metrics: Performance monitoring and observability
//
// Architecture:
//
//	AI Agents → Query Interface → Atomic Index Pointer → Immutable Context Index
//	                ↓
//	         Event Bus (change notifications)
//	                ↓
//	         Context Loader (file watcher/polling)
//
// Performance Targets:
//   - Query latency: <10ms (p95)
//   - Throughput: 1000+ queries/second per agent
//   - Concurrency: 50+ concurrent agents
//   - Memory: <200MB total for 50 agents
//
// Thread Safety:
// All query operations are lock-free using atomic pointer swaps. Context updates
// use copy-on-write semantics with eventual consistency (10 seconds) across agents.
package context
