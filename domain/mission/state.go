package mission

import (
	"fmt"

	"mosaic/domain/shared"
)

// --- Mission Status & Explicit Transition Matrix (SSOT: DOMAIN-MODEL.md §5.2) ---

type MissionStatus string

const (
	MissionDraft           MissionStatus = "draft"
	MissionReady           MissionStatus = "ready"
	MissionRunning         MissionStatus = "running"
	MissionWaitingApproval MissionStatus = "waiting_approval"
	MissionPaused          MissionStatus = "paused"
	MissionCompleted       MissionStatus = "completed"
	MissionFailed          MissionStatus = "failed"
	MissionCancelled       MissionStatus = "cancelled"
)

var missionTransitions = map[MissionStatus]map[MissionStatus]bool{
	MissionDraft: {
		MissionReady:     true,
		MissionCancelled: true,
	},
	MissionReady: {
		MissionRunning:   true,
		MissionCancelled: true,
	},
	MissionRunning: {
		MissionWaitingApproval: true,
		MissionPaused:          true,
		MissionCompleted:       true,
		MissionFailed:          true,
		MissionCancelled:       true,
	},
	MissionWaitingApproval: {
		MissionRunning:   true,
		MissionCompleted: true, // final approval gate directly completes Mission
		MissionFailed:    true,
		MissionCancelled: true,
	},
	MissionPaused: {
		MissionRunning:   true,
		MissionCancelled: true,
	},
	MissionFailed: {
		MissionRunning: true,
	},
}

func CanTransitionMission(from, to MissionStatus) bool {
	return missionTransitions[from][to]
}

func ValidateMissionTransition(from, to MissionStatus) error {
	if !CanTransitionMission(from, to) {
		return fmt.Errorf("%w: mission %s -> %s", shared.ErrInvalidStateTransition, from, to)
	}
	return nil
}

// --- MissionRun Status & Explicit Transition Matrix (SSOT: DOMAIN-MODEL.md §5.3) ---

type RunStatus string

const (
	RunQueued          RunStatus = "queued"
	RunPlanning        RunStatus = "planning"
	RunRunning         RunStatus = "running"
	RunWaitingApproval RunStatus = "waiting_approval"
	RunPaused          RunStatus = "paused"
	RunCompleted       RunStatus = "completed"
	RunFailed          RunStatus = "failed"
	RunCancelled       RunStatus = "cancelled"
)

var runTransitions = map[RunStatus]map[RunStatus]bool{
	RunQueued: {
		RunPlanning:  true,
		RunRunning:   true,
		RunCancelled: true,
		RunFailed:    true,
	},
	RunPlanning: {
		RunRunning:   true,
		RunFailed:    true,
		RunCancelled: true,
	},
	RunRunning: {
		RunWaitingApproval: true,
		RunPaused:          true,
		RunCompleted:       true,
		RunFailed:          true,
		RunCancelled:       true,
	},
	RunWaitingApproval: {
		RunRunning:   true,
		RunCompleted: true,
		RunFailed:    true,
		RunCancelled: true,
	},
	RunPaused: {
		RunRunning:   true,
		RunCancelled: true,
	},
	// Controlled WorkItem retry after run failure (V1.3-T4); whole-mission relaunch still creates a new MissionRun.
	RunFailed: {
		RunRunning: true,
	},
}

func CanTransitionRun(from, to RunStatus) bool {
	return runTransitions[from][to]
}

func ValidateRunTransition(from, to RunStatus) error {
	if !CanTransitionRun(from, to) {
		return fmt.Errorf("%w: mission_run %s -> %s", shared.ErrInvalidStateTransition, from, to)
	}
	return nil
}

// --- WorkItem Status & Explicit Transition Matrix (SSOT: DOMAIN-MODEL.md §5.4) ---

type WorkItemStatus string

const (
	WorkItemPending   WorkItemStatus = "pending"
	WorkItemReady     WorkItemStatus = "ready"
	WorkItemRunning   WorkItemStatus = "running"
	WorkItemBlocked   WorkItemStatus = "blocked"
	WorkItemSucceeded WorkItemStatus = "succeeded"
	WorkItemFailed    WorkItemStatus = "failed"
	WorkItemCancelled WorkItemStatus = "cancelled"
)

var workItemTransitions = map[WorkItemStatus]map[WorkItemStatus]bool{
	WorkItemPending: {
		WorkItemReady:     true,
		WorkItemBlocked:   true,
		WorkItemCancelled: true,
	},
	WorkItemReady: {
		WorkItemRunning:   true,
		WorkItemBlocked:   true,
		WorkItemCancelled: true,
	},
	WorkItemRunning: {
		WorkItemSucceeded: true,
		WorkItemFailed:    true,
		WorkItemReady:     true,
		WorkItemCancelled: true,
	},
	WorkItemBlocked: {
		WorkItemReady:     true,
		WorkItemCancelled: true,
	},
	// Controlled human retry after a run has failed (V1.3-T4): new Execution only; never mutate sealed Executions.
	WorkItemFailed: {
		WorkItemReady: true,
	},
}

func CanTransitionWorkItem(from, to WorkItemStatus) bool {
	return workItemTransitions[from][to]
}

func ValidateWorkItemTransition(from, to WorkItemStatus) error {
	if !CanTransitionWorkItem(from, to) {
		return fmt.Errorf("%w: work_item %s -> %s", shared.ErrInvalidStateTransition, from, to)
	}
	return nil
}

// --- Execution Status & Explicit Transition Matrix (SSOT: DOMAIN-MODEL.md §5.5) ---

type ExecutionStatus string

const (
	ExecutionLeased    ExecutionStatus = "leased"
	ExecutionRunning   ExecutionStatus = "running"
	ExecutionSucceeded ExecutionStatus = "succeeded"
	ExecutionFailed    ExecutionStatus = "failed"
	ExecutionTimedOut  ExecutionStatus = "timed_out"
	ExecutionCancelled ExecutionStatus = "cancelled"
)

var executionTransitions = map[ExecutionStatus]map[ExecutionStatus]bool{
	ExecutionLeased: {
		ExecutionRunning:   true,
		ExecutionFailed:    true,
		ExecutionCancelled: true,
	},
	ExecutionRunning: {
		ExecutionSucceeded: true,
		ExecutionFailed:    true,
		ExecutionTimedOut:  true,
		ExecutionCancelled: true,
	},
}

func CanTransitionExecution(from, to ExecutionStatus) bool {
	return executionTransitions[from][to]
}

func ValidateExecutionTransition(from, to ExecutionStatus) error {
	if !CanTransitionExecution(from, to) {
		return fmt.Errorf("%w: execution %s -> %s", shared.ErrInvalidStateTransition, from, to)
	}
	return nil
}

func (s ExecutionStatus) IsTerminal() bool {
	switch s {
	case ExecutionSucceeded, ExecutionFailed, ExecutionTimedOut, ExecutionCancelled:
		return true
	default:
		return false
	}
}

// --- Approval Status & Explicit Transition Matrix (SSOT: DOMAIN-MODEL.md §5.6) ---

type ApprovalStatus string

const (
	ApprovalPending   ApprovalStatus = "pending"
	ApprovalApproved  ApprovalStatus = "approved"
	ApprovalRejected  ApprovalStatus = "rejected"
	ApprovalExpired   ApprovalStatus = "expired"
	ApprovalCancelled ApprovalStatus = "cancelled"
)

var approvalTransitions = map[ApprovalStatus]map[ApprovalStatus]bool{
	ApprovalPending: {
		ApprovalApproved:  true,
		ApprovalRejected:  true,
		ApprovalExpired:   true,
		ApprovalCancelled: true,
	},
}

func CanTransitionApproval(from, to ApprovalStatus) bool {
	return approvalTransitions[from][to]
}

func ValidateApprovalTransition(from, to ApprovalStatus) error {
	if !CanTransitionApproval(from, to) {
		return fmt.Errorf("%w: approval %s -> %s", shared.ErrInvalidStateTransition, from, to)
	}
	return nil
}
