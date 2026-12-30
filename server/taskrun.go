package server

// The headless entry point (specs/022-headless-ci T003).
//
// A headless run has to drive the engine through the same door the desktop app
// uses, or FR-006 ("a separate hunt loop is a defect") is a promise the code
// cannot keep. startTaskEngine is that door: it decomposes the task's goal,
// emits the round-0 activity the transcript expects, and hands the task to
// Engine.Run. Exposing it costs one method and gives the CLI nothing it could
// not already do by clicking Start in the UI.

// StartTaskRun starts one task's engine and returns once the planner and worker
// loops are running. It returns immediately, like the desktop start: the caller
// waits for the task to reach a terminal status rather than for the run itself.
//
// It is the same entry point the desktop app drives; a caller that wanted a
// different hunt loop would have to write one, which is the point.
func (s *Server) StartTaskRun(t *Task) {
	if s == nil || t == nil {
		return
	}
	s.startTaskEngine(t)
}
