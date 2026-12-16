package evmwalletoperations

import (
	"slices"
	"testing"
)

func TestInternalWalletOperationFieldsAreNotExposed(t *testing.T) {
	t.Parallel()

	wakeGeneration := 0
	operation := WalletOperation{
		WalletSessionReservationConsumed:  true,
		VaultDepositFailureWakeGeneration: &wakeGeneration,
	}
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
	if got := operation.GetValueByTag("vault_deposit_failure_wake_generation"); got != &wakeGeneration {
		t.Fatalf("GetValueByTag(vault_deposit_failure_wake_generation) = %#v, want pointer to zero", got)
	}
	if !slices.Contains(operation.Fields(), "vault_deposit_failure_wake_generation") {
		t.Fatal("WalletOperation.Fields() omitted the internal deposit failure wake generation")
	}
	if _, exposed := operation.ToJSON()["vault_deposit_failure_wake_generation"]; exposed {
		t.Fatal("WalletOperation.ToJSON() exposed internal deposit failure wake generation")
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
