package queueadapter

import (
	"context"

	"go.laravel.com/queue"
	"go.laravel.com/workflow"

	"mosaic/application/ports"
)

// JobDispatcher adapts go.laravel.com/queue to application/ports.JobDispatcher.
type JobDispatcher struct{}

var _ ports.JobDispatcher = JobDispatcher{}

func (JobDispatcher) Dispatch(ctx context.Context, job any) (string, error) {
	id, err := queue.Dispatch(ctx, job)
	if err != nil {
		return "", err
	}
	return string(id), nil
}

// WorkflowEngine adapts go.laravel.com/workflow to application/ports.WorkflowEnginePort.
type WorkflowEngine struct{}

var _ ports.WorkflowEnginePort = WorkflowEngine{}

func (WorkflowEngine) Start(ctx context.Context, wf any) (string, error) {
	id, err := workflow.Start(ctx, wf)
	if err != nil {
		return "", err
	}
	return string(id), nil
}

func (WorkflowEngine) Cancel(ctx context.Context, runID string, reason string) (bool, error) {
	return workflow.Cancel(ctx, workflow.RunID(runID), reason)
}

func (WorkflowEngine) ResumeApproval(ctx context.Context, token string, decision string) (bool, error) {
	res, err := workflow.Resume(ctx, workflow.Token[string](token), decision)
	if err != nil {
		return false, err
	}
	return res == workflow.ResumeDelivered, nil
}
