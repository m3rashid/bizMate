package workflow

import (
	"context"
	"encoding/json"
	"errors"

	"bizMate/internal/data/repository"
	"bizMate/internal/platform/jobs"
)

// Job is the whole message: the worker reads the run from Postgres, so the queue carries only a pointer.
type Job struct {
	RunID       string `json:"run_id"`
	WorkspaceID string `json:"workspace_id"`
	NodeID      string `json:"node_id,omitempty"`
}

// jobQueue is set once at startup; when nil the engine executes inline, keeping single-process dev and tests working.
var jobQueue jobs.Queue

func SetQueue(q jobs.Queue) {
	jobQueue = q
}

func encodeJob(job Job) []byte {
	body, _ := json.Marshal(job)
	return body
}

var errQueueNotConfigured = errors.New("workflow queue is not configured")

// enqueueRun sends one run to the queue; on failure it stays queued for the reconciler, never inline (would run twice).
func enqueueRun(run repository.WorkflowRun) error {
	if jobQueue == nil {
		return errQueueNotConfigured
	}
	return jobQueue.Send(context.Background(), encodeJob(Job{RunID: run.ID.String(), WorkspaceID: run.WorkspaceID.String()}))
}
