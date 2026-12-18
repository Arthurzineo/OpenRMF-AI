package organizational_profile

import (
	"errors"
	"testing"
)

func TestCreateRequestValidate(t *testing.T) {
	low := -1
	high := 6
	invalidPriority := "urgent"
	invalidStatus := "done"
	malformedDate := "2026/05/14"
	validPriority := string(PriorityHigh)
	validStatus := string(StatusInProgress)
	validDate := "2026-05-14"
	level := 3
	planNotes := "Prioritize treatment planning after owner assignment."

	tests := []struct {
		name      string
		request   CreateRequest
		wantField string
		wantErr   bool
	}{
		{
			name:      "missing function",
			request:   CreateRequest{Title: "Inventory controls"},
			wantField: "function",
			wantErr:   true,
		},
		{
			name:      "invalid function",
			request:   CreateRequest{Function: "identify", Title: "Inventory controls"},
			wantField: "function",
			wantErr:   true,
		},
		{
			name:      "current level below range",
			request:   CreateRequest{Function: string(FunctionGovern), Title: "Inventory controls", CurrentLevel: &low},
			wantField: "current_level",
			wantErr:   true,
		},
		{
			name:      "target level above range",
			request:   CreateRequest{Function: string(FunctionGovern), Title: "Inventory controls", TargetLevel: &high},
			wantField: "target_level",
			wantErr:   true,
		},
		{
			name:      "invalid priority",
			request:   CreateRequest{Function: string(FunctionGovern), Title: "Inventory controls", Priority: &invalidPriority},
			wantField: "priority",
			wantErr:   true,
		},
		{
			name:      "invalid status",
			request:   CreateRequest{Function: string(FunctionGovern), Title: "Inventory controls", Status: &invalidStatus},
			wantField: "status",
			wantErr:   true,
		},
		{
			name:      "malformed due date",
			request:   CreateRequest{Function: string(FunctionGovern), Title: "Inventory controls", DueDate: &malformedDate},
			wantField: "due_date",
			wantErr:   true,
		},
		{
			name:      "empty title",
			request:   CreateRequest{Function: string(FunctionGovern), Title: "   "},
			wantField: "title",
			wantErr:   true,
		},
		{
			name: "happy path",
			request: CreateRequest{
				Function:     string(FunctionGovern),
				Title:        "Inventory controls",
				CurrentLevel: &level,
				TargetLevel:  &level,
				Priority:     &validPriority,
				PlanNotes:    &planNotes,
				Status:       &validStatus,
				DueDate:      &validDate,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errs, err := tt.request.Validate()
			if tt.wantErr {
				if !errors.Is(err, ErrInvalid) {
					t.Fatalf("Validate() error = %v, want %v", err, ErrInvalid)
				}
				if len(errs[tt.wantField]) == 0 {
					t.Fatalf("Validate() errors[%q] is empty; got %#v", tt.wantField, errs)
				}
				return
			}
			if err != nil {
				t.Fatalf("Validate() error = %v", err)
			}
			if errs != nil {
				t.Fatalf("Validate() errors = %#v, want nil", errs)
			}
		})
	}
}

func TestUpdateRequestValidate(t *testing.T) {
	title := "   "
	invalidPriority := "urgent"
	invalidStatus := "done"
	malformedDate := "14-05-2026"
	low := -1
	high := 6
	planNotes := "Free-form planning note."

	tests := []struct {
		name      string
		request   UpdateRequest
		wantField string
		wantErr   bool
	}{
		{name: "empty title", request: UpdateRequest{Title: &title}, wantField: "title", wantErr: true},
		{name: "current level below range", request: UpdateRequest{CurrentLevel: &low}, wantField: "current_level", wantErr: true},
		{name: "target level above range", request: UpdateRequest{TargetLevel: &high}, wantField: "target_level", wantErr: true},
		{name: "invalid priority", request: UpdateRequest{Priority: &invalidPriority}, wantField: "priority", wantErr: true},
		{name: "invalid status", request: UpdateRequest{Status: &invalidStatus}, wantField: "status", wantErr: true},
		{name: "malformed due date", request: UpdateRequest{DueDate: &malformedDate}, wantField: "due_date", wantErr: true},
		{name: "happy path", request: UpdateRequest{PlanNotes: &planNotes}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errs, err := tt.request.Validate()
			if tt.wantErr {
				if !errors.Is(err, ErrInvalid) {
					t.Fatalf("Validate() error = %v, want %v", err, ErrInvalid)
				}
				if len(errs[tt.wantField]) == 0 {
					t.Fatalf("Validate() errors[%q] is empty; got %#v", tt.wantField, errs)
				}
				return
			}
			if err != nil {
				t.Fatalf("Validate() error = %v", err)
			}
			if errs != nil {
				t.Fatalf("Validate() errors = %#v, want nil", errs)
			}
		})
	}
}

func TestListRequestValidate(t *testing.T) {
	invalidFunction := "identify"
	invalidPriority := "urgent"
	invalidStatus := "done"
	validFunction := string(FunctionGovern)
	validPriority := string(PriorityHigh)
	validStatus := string(StatusInProgress)

	tests := []struct {
		name      string
		request   ListRequest
		wantField string
		wantErr   bool
	}{
		{name: "invalid function", request: ListRequest{Function: &invalidFunction}, wantField: "function", wantErr: true},
		{name: "invalid priority", request: ListRequest{Priority: &invalidPriority}, wantField: "priority", wantErr: true},
		{name: "invalid status", request: ListRequest{Status: &invalidStatus}, wantField: "status", wantErr: true},
		{name: "happy path", request: ListRequest{Function: &validFunction, Priority: &validPriority, Status: &validStatus}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errs, err := tt.request.Validate()
			if tt.wantErr {
				if !errors.Is(err, ErrInvalid) {
					t.Fatalf("Validate() error = %v, want %v", err, ErrInvalid)
				}
				if len(errs[tt.wantField]) == 0 {
					t.Fatalf("Validate() errors[%q] is empty; got %#v", tt.wantField, errs)
				}
				return
			}
			if err != nil {
				t.Fatalf("Validate() error = %v", err)
			}
			if errs != nil {
				t.Fatalf("Validate() errors = %#v, want nil", errs)
			}
		})
	}
}
