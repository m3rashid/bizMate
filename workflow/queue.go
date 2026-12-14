package workflow

import (
	"context"
	"encoding/json"
	"errors"

	"bizMate/queue"
	"bizMate/repository"
)

// Job is the whole message: the worker reads the run from Postgres, so the
// queue only carries a pointer.
type Job struct {
	RunID       string `json:"run_id"`
	WorkspaceID string `json:"workspace_id"`
	NodeID      string `json:"node_id,omitempty"`
}

// jobQueue and commandQueue are set once at startup. When they are nil the
// engine executes inline, which keeps single-process dev and tests working.
var (
	jobQueue     queue.Queue
	commandQueue queue.Queue
)

func SetQueue(q queue.Queue) {
	jobQueue = q
}

func SetCommandQueue(q queue.Queue) {
	commandQueue = q
}

func encodeJob(job Job) []byte {
	body, _ := json.Marshal(job)
	return body
}

var errQueueNotConfigured = errors.New("workflow queue is not configured")

// enqueueRun sends one run to the queue. Callers keep the run queued when the
// send fails: the reconciler re-sends it, so falling back to inline execution
// would risk running it twice.
func enqueueRun(run repository.WorkflowRun) error {
	if jobQueue == nil {
		return errQueueNotConfigured
	}
	return jobQueue.Send(context.Background(), encodeJob(Job{RunID: run.ID.String(), WorkspaceID: run.WorkspaceID.String()}))
}
