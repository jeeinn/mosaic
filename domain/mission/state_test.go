package mission_test

import (
	"errors"
	"testing"

	"mosaic/domain/mission"
	"mosaic/domain/shared"
)

func TestMissionStateMatrixPositiveAndNegative(t *testing.T) {
	// Key valid edges including waiting_approval -> completed (DOMAIN-MODEL.md §5.2)
	valid := [][2]mission.MissionStatus{
		{mission.MissionDraft, mission.MissionReady},
		{mission.MissionReady, mission.MissionRunning},
		{mission.MissionRunning, mission.MissionWaitingApproval},
		{mission.MissionWaitingApproval, mission.MissionCompleted},
		{mission.MissionWaitingApproval, mission.MissionRunning},
		{mission.MissionWaitingApproval, mission.MissionFailed},
		{mission.MissionWaitingApproval, mission.MissionCancelled},
		{mission.MissionPaused, mission.MissionRunning},
		{mission.MissionFailed, mission.MissionRunning},
	}
	for _, edge := range valid {
		if err := mission.ValidateMissionTransition(edge[0], edge[1]); err != nil {
			t.Errorf("expected valid mission transition %s -> %s, got err: %v", edge[0], edge[1], err)
		}
	}

	// Illegal edges must return ErrInvalidStateTransition
	illegal := [][2]mission.MissionStatus{
		{mission.MissionDraft, mission.MissionCompleted},
		{mission.MissionReady, mission.MissionCompleted},
		{mission.MissionCompleted, mission.MissionRunning},
		{mission.MissionCompleted, mission.MissionFailed},
		{mission.MissionCancelled, mission.MissionRunning},
		{mission.MissionPaused, mission.MissionCompleted},
	}
	for _, edge := range illegal {
		err := mission.ValidateMissionTransition(edge[0], edge[1])
		if !errors.Is(err, shared.ErrInvalidStateTransition) {
			t.Errorf("expected ErrInvalidStateTransition for mission %s -> %s, got: %v", edge[0], edge[1], err)
		}
	}
}

func TestRunWorkItemAndExecutionMatrices(t *testing.T) {
	if err := mission.ValidateRunTransition(mission.RunWaitingApproval, mission.RunCompleted); err != nil {
		t.Fatalf("expected run waiting_approval -> completed allowed: %v", err)
	}
	if err := mission.ValidateRunTransition(mission.RunCompleted, mission.RunRunning); !errors.Is(err, shared.ErrInvalidStateTransition) {
		t.Fatalf("expected run completed -> running rejected, got %v", err)
	}
	if err := mission.ValidateRunTransition(mission.RunFailed, mission.RunRunning); err != nil {
		t.Fatalf("expected run failed -> running (controlled retry) allowed: %v", err)
	}
	if err := mission.ValidateWorkItemTransition(mission.WorkItemRunning, mission.WorkItemReady); err != nil {
		t.Fatalf("expected work_item running -> ready (retry) allowed: %v", err)
	}
	if err := mission.ValidateWorkItemTransition(mission.WorkItemFailed, mission.WorkItemReady); err != nil {
		t.Fatalf("expected work_item failed -> ready (controlled retry) allowed: %v", err)
	}
	if err := mission.ValidateWorkItemTransition(mission.WorkItemSucceeded, mission.WorkItemFailed); !errors.Is(err, shared.ErrInvalidStateTransition) {
		t.Fatalf("expected work_item succeeded -> failed rejected, got %v", err)
	}
	if err := mission.ValidateExecutionTransition(mission.ExecutionLeased, mission.ExecutionRunning); err != nil {
		t.Fatalf("expected execution leased -> running allowed: %v", err)
	}
	if err := mission.ValidateExecutionTransition(mission.ExecutionSucceeded, mission.ExecutionRunning); !errors.Is(err, shared.ErrInvalidStateTransition) {
		t.Fatalf("expected execution succeeded -> running rejected, got %v", err)
	}
}
