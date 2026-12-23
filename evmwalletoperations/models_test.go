package evmwalletoperations

import (
	"encoding/json"
	"testing"
)

func TestInternalWalletOperationFieldsAreNotExposed(t *testing.T) {
	t.Parallel()

	operation := WalletOperation{WalletSessionReservationConsumed: true}
	if got := operation.GetValueByTag(
		"wallet_session_reservation_consumed",
	); got != true {
		t.Fatalf(
			"GetValueByTag(wallet_session_reservation_consumed) = %#v, want true",
			got,
		)
	}
	if _, exposed := operation.ToJSON()["wallet_session_reservation_consumed"]; exposed {
		t.Fatal(
			"WalletOperation.ToJSON() exposed internal reservation consumption",
		)
	}
}

func TestWalletOperationLogicalActionProjection(t *testing.T) {
	t.Parallel()

	action := "custody_funding"
	for _, tt := range []struct {
		name     string
		action   *string
		wantJSON string
	}{
		{name: "unknown"},
		{name: "stored", action: &action, wantJSON: `"custody_funding"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			operation := WalletOperation{LogicalAction: tt.action}
			if got := operation.ToJSON()["logical_action"]; got != tt.action {
				t.Fatalf("ToJSON logical_action = %#v, want %#v", got, tt.action)
			}

			data, err := json.Marshal(operation)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(data, &fields); err != nil {
				t.Fatal(err)
			}
			if got := string(fields["logical_action"]); got != tt.wantJSON {
				t.Fatalf("JSON logical_action = %q, want %q", got, tt.wantJSON)
			}
		})
	}
}

func TestOperationStatusValidation(t *testing.T) {
	t.Parallel()

	for _, status := range []OperationStatusT{"created", "submitted", "confirmed", "failed", "reorged"} {
		if err := status.IsValid(); err != nil {
			t.Errorf("rejected persisted status %q: %v", status, err)
		}
	}
	if err := OperationStatusT("reversed").IsValid(); err == nil {
		t.Error("accepted obsolete status reversed")
	}
}

func TestTransactionFromAddressProjection(t *testing.T) {
	t.Parallel()

	fromAddress := "0x1111111111111111111111111111111111111111"
	operation := WalletOperation{TransactionFromAddress: &fromAddress}

	if got := operation.GetValueByTag(
		"transaction_from_address",
	); got != operation.TransactionFromAddress {
		t.Fatalf(
			"GetValueByTag(transaction_from_address) = %#v, want %#v",
			got,
			operation.TransactionFromAddress,
		)
	}
	if got := operation.ToJSON()["transaction_from_address"]; got != operation.TransactionFromAddress {
		t.Fatalf(
			"ToJSON transaction_from_address = %#v, want %#v",
			got,
			operation.TransactionFromAddress,
		)
	}
}

func TestWalletOperationProgressEvidenceProjection(t *testing.T) {
	t.Parallel()

	receiptStatus := "success"
	actionStatus := "verified"
	operation := WalletOperation{
		ReceiptExecutionStatus: &receiptStatus,
		ExpectedActionStatus:   &actionStatus,
	}

	for field, want := range map[string]any{
		"receipt_execution_status":     operation.ReceiptExecutionStatus,
		"expected_action_status":       operation.ExpectedActionStatus,
		"expected_action_failure_code": operation.ExpectedActionFailureCode,
	} {
		if got := operation.GetValueByTag(field); got != want {
			t.Fatalf("GetValueByTag(%s) = %#v, want %#v", field, got, want)
		}
		if got := operation.ToJSON()[field]; got != want {
			t.Fatalf("ToJSON[%s] = %#v, want %#v", field, got, want)
		}
	}
}
