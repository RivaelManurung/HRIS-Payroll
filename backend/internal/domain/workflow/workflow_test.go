package workflow_test

import (
	"testing"

	"sistem-payroll/backend/internal/domain/workflow"
)

func TestWorkflowEngine(t *testing.T) {
	defs := []workflow.StepDefinition{
		{StepNumber: 1, ApproverRole: "Supervisor"},
		{StepNumber: 2, ApproverRole: "HR Payroll"},
	}

	t.Run("1. Multi-step progression to full approval", func(t *testing.T) {
		inst, err := workflow.NewInstance("WF-001", "leave", "LEAVE-123", defs)
		if err != nil {
			t.Fatalf("Failed to create workflow: %v", err)
		}

		if inst.Status != workflow.StatusInProgress || inst.CurrentStep != 1 {
			t.Errorf("Expected initial state in_progress at step 1")
		}

		// Step 1: Supervisor approves
		isFinal, err := inst.Approve("USER-SUP-01", "Approved by supervisor")
		if err != nil || isFinal || inst.CurrentStep != 2 {
			t.Errorf("Step 1 failed to advance to step 2")
		}

		// Step 2: HR Payroll approves (Final step)
		isFinal, err = inst.Approve("USER-HR-01", "Approved by HR")
		if err != nil || !isFinal || inst.Status != workflow.StatusApproved {
			t.Errorf("Step 2 failed to finalize workflow to approved status")
		}
	})

	t.Run("2. Step rejection terminates workflow", func(t *testing.T) {
		inst, _ := workflow.NewInstance("WF-002", "leave", "LEAVE-456", defs)
		err := inst.Reject("USER-SUP-01", "Insufficient coverage")
		if err != nil || inst.Status != workflow.StatusRejected {
			t.Errorf("Workflow rejection failed to set status to rejected")
		}
	})

	t.Run("3. Request cancellation terminates workflow", func(t *testing.T) {
		inst, _ := workflow.NewInstance("WF-003", "leave", "LEAVE-789", defs)
		err := inst.Cancel()
		if err != nil || inst.Status != workflow.StatusCancelled {
			t.Errorf("Workflow cancellation failed")
		}
	})
}
