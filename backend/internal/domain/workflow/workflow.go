package workflow

import (
	"errors"
	"fmt"
)

type StepDefinition struct {
	StepNumber   int    `json:"step"`
	ApproverRole string `json:"role"` // "Supervisor", "HR Payroll", "Finance", "Approver"
}

type StepStatus string

const (
	StepPending  StepStatus = "pending"
	StepApproved StepStatus = "approved"
	StepRejected StepStatus = "rejected"
)

type InstanceStatus string

const (
	StatusInProgress InstanceStatus = "in_progress"
	StatusApproved   InstanceStatus = "approved"
	StatusRejected   InstanceStatus = "rejected"
	StatusCancelled  InstanceStatus = "cancelled"
)

type StepRecord struct {
	StepNumber     int        `json:"step_number"`
	ApproverRole   string     `json:"approver_role"`
	ApproverUserID string     `json:"approver_user_id,omitempty"`
	Status         StepStatus `json:"status"`
	Comments       string     `json:"comments,omitempty"`
}

type Instance struct {
	ID          string         `json:"id"`
	ModuleType  string         `json:"module_type"`
	EntityID    string         `json:"entity_id"`
	CurrentStep int            `json:"current_step"`
	Status      InstanceStatus `json:"status"`
	Steps       []StepRecord   `json:"steps"`
}

// NewInstance creates a fresh approval workflow instance based on step definitions
func NewInstance(id, moduleType, entityID string, defs []StepDefinition) (Instance, error) {
	if len(defs) == 0 {
		return Instance{}, errors.New("definisi alur persetujuan harus memiliki minimal 1 langkah")
	}

	steps := make([]StepRecord, len(defs))
	for i, d := range defs {
		status := StepPending
		steps[i] = StepRecord{
			StepNumber:   d.StepNumber,
			ApproverRole: d.ApproverRole,
			Status:       status,
		}
	}

	return Instance{
		ID:          id,
		ModuleType:  moduleType,
		EntityID:    entityID,
		CurrentStep: 1,
		Status:      StatusInProgress,
		Steps:       steps,
	}, nil
}

// Approve transitions the current step to approved and advances to next step or finalizes
func (inst *Instance) Approve(approverUserID, comments string) (isFinalApproval bool, err error) {
	if inst.Status != StatusInProgress {
		return false, fmt.Errorf("alur persetujuan sudah berakhir dengan status '%s'", inst.Status)
	}

	currIdx := inst.CurrentStep - 1
	if currIdx < 0 || currIdx >= len(inst.Steps) {
		return false, errors.New("langkah alur persetujuan tidak valid")
	}

	inst.Steps[currIdx].Status = StepApproved
	inst.Steps[currIdx].ApproverUserID = approverUserID
	inst.Steps[currIdx].Comments = comments

	if inst.CurrentStep >= len(inst.Steps) {
		// Final step reached
		inst.Status = StatusApproved
		return true, nil
	}

	// Advance to next step
	inst.CurrentStep++
	return false, nil
}

// Reject terminates the workflow with rejected status
func (inst *Instance) Reject(approverUserID, comments string) error {
	if inst.Status != StatusInProgress {
		return fmt.Errorf("alur persetujuan sudah berakhir dengan status '%s'", inst.Status)
	}

	currIdx := inst.CurrentStep - 1
	if currIdx < 0 || currIdx >= len(inst.Steps) {
		return errors.New("langkah alur persetujuan tidak valid")
	}

	inst.Steps[currIdx].Status = StepRejected
	inst.Steps[currIdx].ApproverUserID = approverUserID
	inst.Steps[currIdx].Comments = comments
	inst.Status = StatusRejected
	return nil
}

// Cancel terminates the workflow with cancelled status
func (inst *Instance) Cancel() error {
	if inst.Status != StatusInProgress {
		return fmt.Errorf("pengajuan sudah berstatus '%s' dan tidak dapat dibatalkan", inst.Status)
	}
	inst.Status = StatusCancelled
	return nil
}
