package evmwalletoperations

import (
	"slices"

	"github.com/pkg/errors"
)

type OperationTypeT string
type OperationStatusT string
type OperationSourceT string

const (
	OperationTypeDeposit      OperationTypeT = "deposit"
	OperationTypeWithdrawal   OperationTypeT = "withdrawal"
	OperationTypeInvestment   OperationTypeT = "investment"
	OperationTypeContractCall OperationTypeT = "contract_call"
)

const (
	OperationStatusCreated   OperationStatusT = "created"
	OperationStatusSubmitted OperationStatusT = "submitted"
	OperationStatusConfirmed OperationStatusT = "confirmed"
	OperationStatusFailed    OperationStatusT = "failed"
	OperationStatusReorged   OperationStatusT = "reorged"
)

const (
	OperationSourceWebhook  OperationSourceT = "webhook"
	OperationSourcePlatform OperationSourceT = "platform"
	OperationSourceChain    OperationSourceT = "chain"
)

func AllOperationTypeT() []OperationTypeT {
	return []OperationTypeT{
		OperationTypeDeposit,
		OperationTypeWithdrawal,
		OperationTypeInvestment,
		OperationTypeContractCall,
	}
}

func AllOperationStatusT() []OperationStatusT {
	return []OperationStatusT{
		OperationStatusCreated,
		OperationStatusSubmitted,
		OperationStatusConfirmed,
		OperationStatusFailed,
		OperationStatusReorged,
	}
}

// IsValid checks whether the status is a PostgreSQL wallet operation status.
func (value OperationStatusT) IsValid() error {
	if !slices.Contains(AllOperationStatusT(), value) {
		return errors.New("enum is not valid")
	}
	return nil
}

func AllOperationSourceT() []OperationSourceT {
	return []OperationSourceT{OperationSourceWebhook, OperationSourcePlatform, OperationSourceChain}
}

const (
	AppLabel  = "evm"
	ModelName = "wallet_operations"
	TableName = "evm_wallet_operations"

	pkgName = "models/evmwalletoperations"
)
