package zero_trust_workload_identity_manager

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/openshift/zero-trust-workload-identity-manager/api/v1alpha1"
	"github.com/openshift/zero-trust-workload-identity-manager/pkg/controller/status"
	"github.com/openshift/zero-trust-workload-identity-manager/pkg/controller/utils"
)

func TestSetCreateOnlyModeCondition(t *testing.T) {
	tests := []struct {
		name                             string
		anyOperandHasCreateOnlyCondition bool
		anyCreateOnlyModeEnabled         bool
		expectConditionSet               bool
		expectedStatus                   metav1.ConditionStatus
		expectedReason                   string
	}{
		{
			name:                             "CreateOnlyMode enabled on at least one operand",
			anyOperandHasCreateOnlyCondition: true,
			anyCreateOnlyModeEnabled:         true,
			expectConditionSet:               true,
			expectedStatus:                   metav1.ConditionTrue,
			expectedReason:                   utils.CreateOnlyModeEnabled,
		},
		{
			name:                             "CreateOnlyMode condition present but disabled",
			anyOperandHasCreateOnlyCondition: true,
			anyCreateOnlyModeEnabled:         false,
			expectConditionSet:               true,
			expectedStatus:                   metav1.ConditionFalse,
			expectedReason:                   utils.CreateOnlyModeDisabled,
		},
		{
			name:                             "No operand has CreateOnlyMode condition",
			anyOperandHasCreateOnlyCondition: false,
			anyCreateOnlyModeEnabled:         false,
			expectConditionSet:               false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			statusMgr := status.NewManager(nil)
			setCreateOnlyModeCondition(statusMgr, tt.anyOperandHasCreateOnlyCondition, tt.anyCreateOnlyModeEnabled)

			conditions := statusMgr.GetConditions()
			cond, exists := conditions[CreateOnlyMode]

			if tt.expectConditionSet && !exists {
				t.Error("Expected CreateOnlyMode condition to be set")
				return
			}
			if !tt.expectConditionSet && exists {
				t.Error("Expected CreateOnlyMode condition NOT to be set")
				return
			}
			if tt.expectConditionSet {
				if cond.Status != tt.expectedStatus {
					t.Errorf("Expected status %s, got %s", tt.expectedStatus, cond.Status)
				}
				if cond.Reason != tt.expectedReason {
					t.Errorf("Expected reason %s, got %s", tt.expectedReason, cond.Reason)
				}
			}
		})
	}
}

func TestProcessOperandStatus(t *testing.T) {
	tests := []struct {
		name                             string
		operand                          v1alpha1.OperandStatus
		expectedAllReady                 bool
		expectedAnyCreateOnlyModeEnabled bool
	}{
		{
			name: "Ready operand without CreateOnlyMode",
			operand: v1alpha1.OperandStatus{
				Name:  "cluster",
				Kind:  "SpireServer",
				Ready: "true",
			},
			expectedAllReady:                 true,
			expectedAnyCreateOnlyModeEnabled: false,
		},
		{
			name: "Ready operand with CreateOnlyMode enabled",
			operand: v1alpha1.OperandStatus{
				Name:  "cluster",
				Kind:  "SpireServer",
				Ready: "true",
				Conditions: []metav1.Condition{
					{
						Type:   utils.CreateOnlyModeStatusType,
						Status: metav1.ConditionTrue,
						Reason: utils.CreateOnlyModeEnabled,
					},
				},
			},
			expectedAllReady:                 true,
			expectedAnyCreateOnlyModeEnabled: true,
		},
		{
			name: "Ready operand with CreateOnlyMode disabled",
			operand: v1alpha1.OperandStatus{
				Name:  "cluster",
				Kind:  "SpireServer",
				Ready: "true",
				Conditions: []metav1.Condition{
					{
						Type:   utils.CreateOnlyModeStatusType,
						Status: metav1.ConditionFalse,
						Reason: utils.CreateOnlyModeDisabled,
					},
				},
			},
			expectedAllReady:                 true,
			expectedAnyCreateOnlyModeEnabled: false,
		},
		{
			name: "Not-ready operand",
			operand: v1alpha1.OperandStatus{
				Name:    "cluster",
				Kind:    "SpireServer",
				Ready:   "false",
				Message: "Not ready",
				Conditions: []metav1.Condition{
					{
						Type:   v1alpha1.Ready,
						Status: metav1.ConditionFalse,
						Reason: v1alpha1.ReasonFailed,
					},
				},
			},
			expectedAllReady:                 false,
			expectedAnyCreateOnlyModeEnabled: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			state := &operandAggregateState{
				allReady: true,
			}
			processOperandStatus(tt.operand, state)

			if state.allReady != tt.expectedAllReady {
				t.Errorf("Expected allReady=%v, got %v", tt.expectedAllReady, state.allReady)
			}
			if state.anyCreateOnlyModeEnabled != tt.expectedAnyCreateOnlyModeEnabled {
				t.Errorf("Expected anyCreateOnlyModeEnabled=%v, got %v",
					tt.expectedAnyCreateOnlyModeEnabled, state.anyCreateOnlyModeEnabled)
			}
		})
	}
}

func TestReadyConditionWithCreateOnlyMode(t *testing.T) {
	tests := []struct {
		name                     string
		allReady                 bool
		anyCreateOnlyModeEnabled bool
		notCreatedCount          int
		failedCount              int
		expectedReadyStatus      metav1.ConditionStatus
		expectedReadyReason      string
	}{
		{
			name:                     "All ready, no CreateOnlyMode",
			allReady:                 true,
			anyCreateOnlyModeEnabled: false,
			expectedReadyStatus:      metav1.ConditionTrue,
			expectedReadyReason:      v1alpha1.ReasonReady,
		},
		{
			name:                     "All ready, CreateOnlyMode enabled",
			allReady:                 true,
			anyCreateOnlyModeEnabled: true,
			expectedReadyStatus:      metav1.ConditionTrue,
			expectedReadyReason:      v1alpha1.ReasonReadyWithCreateOnly,
		},
		{
			name:                     "Not ready with failures, CreateOnlyMode enabled",
			allReady:                 false,
			anyCreateOnlyModeEnabled: true,
			failedCount:              1,
			expectedReadyStatus:      metav1.ConditionFalse,
			expectedReadyReason:      v1alpha1.ReasonFailed,
		},
		{
			name:                     "Not created operands, no CreateOnlyMode",
			allReady:                 false,
			anyCreateOnlyModeEnabled: false,
			notCreatedCount:          1,
			expectedReadyStatus:      metav1.ConditionFalse,
			expectedReadyReason:      v1alpha1.ReasonInProgress,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			statusMgr := status.NewManager(nil)

			result := operandAggregateResult{
				allReady:                 tt.allReady,
				anyCreateOnlyModeEnabled: tt.anyCreateOnlyModeEnabled,
				notCreatedCount:          tt.notCreatedCount,
				failedCount:              tt.failedCount,
				operandStatuses: []v1alpha1.OperandStatus{
					{Name: "cluster", Kind: "SpireServer", Ready: boolToReadyString(tt.allReady)},
				},
			}

			if result.allReady {
				statusMgr.AddCondition(OperandsAvailable, v1alpha1.ReasonReady,
					"All operand CRs are ready", metav1.ConditionTrue)
				if result.anyCreateOnlyModeEnabled {
					statusMgr.AddCondition(v1alpha1.Ready, v1alpha1.ReasonReadyWithCreateOnly,
						"All components are ready, but create-only mode is enabled on one or more operands",
						metav1.ConditionTrue)
				} else {
					statusMgr.AddCondition(v1alpha1.Ready, v1alpha1.ReasonReady,
						"All components are ready", metav1.ConditionTrue)
				}
			} else if result.notCreatedCount > 0 && result.failedCount == 0 {
				statusMgr.AddCondition(v1alpha1.Ready, v1alpha1.ReasonInProgress,
					"Waiting for operands", metav1.ConditionFalse)
			} else {
				statusMgr.AddCondition(v1alpha1.Ready, v1alpha1.ReasonFailed,
					"Some operands not ready", metav1.ConditionFalse)
			}

			conditions := statusMgr.GetConditions()
			readyCond, exists := conditions[v1alpha1.Ready]
			if !exists {
				t.Fatal("Expected Ready condition to be set")
			}

			if readyCond.Status != tt.expectedReadyStatus {
				t.Errorf("Expected Ready status %s, got %s", tt.expectedReadyStatus, readyCond.Status)
			}
			if readyCond.Reason != tt.expectedReadyReason {
				t.Errorf("Expected Ready reason %s, got %s", tt.expectedReadyReason, readyCond.Reason)
			}
		})
	}
}

func TestClassifyOperandState(t *testing.T) {
	tests := []struct {
		name           string
		operand        v1alpha1.OperandStatus
		readyCondition *metav1.Condition
		expected       operandStateClassification
	}{
		{
			name:     "Ready operand",
			operand:  v1alpha1.OperandStatus{Ready: "true"},
			expected: operandReady,
		},
		{
			name:    "Not found operand",
			operand: v1alpha1.OperandStatus{Ready: "false", Message: OperandMessageCRNotFound},
			readyCondition: &metav1.Condition{
				Reason: OperandStateNotFound,
			},
			expected: operandProgressing,
		},
		{
			name:    "Failed operand",
			operand: v1alpha1.OperandStatus{Ready: "false", Message: "Something failed"},
			readyCondition: &metav1.Condition{
				Reason: v1alpha1.ReasonFailed,
			},
			expected: operandFailed,
		},
		{
			name:    "Progressing operand via reason",
			operand: v1alpha1.OperandStatus{Ready: "false", Message: "Starting"},
			readyCondition: &metav1.Condition{
				Reason: v1alpha1.ReasonInProgress,
			},
			expected: operandProgressing,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := classifyOperandState(tt.operand, tt.readyCondition)
			if result != tt.expected {
				t.Errorf("Expected %s, got %s", tt.expected, result)
			}
		})
	}
}

func boolToReadyString(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
