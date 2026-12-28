package evmturnkey

const (
	ActivityStatusCreated         = "ACTIVITY_STATUS_CREATED"
	ActivityStatusPending         = "ACTIVITY_STATUS_PENDING"
	ActivityStatusCompleted       = "ACTIVITY_STATUS_COMPLETED"
	ActivityStatusFailed          = "ACTIVITY_STATUS_FAILED"
	ActivityStatusRejected        = "ACTIVITY_STATUS_REJECTED"
	ActivityStatusConsensusNeeded = "ACTIVITY_STATUS_CONSENSUS_NEEDED"

	CreateSubOrganizationActivityType = "ACTIVITY_TYPE_CREATE_SUB_ORGANIZATION_V8"
)

const (
	OTPAttemptStateInitPending           = "init_pending"
	OTPAttemptStateOTPIssued             = "otp_issued"
	OTPAttemptStateVerifyPending         = "verify_pending"
	OTPAttemptStateVerified              = "verified"
	OTPAttemptStateCreatePending         = "create_pending"
	OTPAttemptStateChildCreated          = "child_created"
	OTPAttemptStateConsumed              = "consumed"
	OTPAttemptStateExpired               = "expired"
	OTPAttemptStateFailed                = "failed"
	OTPAttemptStateCreateSubmitting      = "create_submitting"
	OTPAttemptStateCreateCreated         = "create_created"
	OTPAttemptStateCreateConsensusNeeded = "create_consensus_needed"
	OTPAttemptStateCreateFailed          = "create_failed"
	OTPAttemptStateCreateRejected        = "create_rejected"
	OTPAttemptStateCreateUnresolved      = "create_unresolved"
)

const (
	WalletBootstrapStatePending         = "pending"
	WalletBootstrapStateVerified        = "verified"
	WalletBootstrapStateDelegatedFound  = "delegated_found"
	WalletBootstrapStateNonRootVerified = "non_root_verified"
	WalletBootstrapStatePolicyVerified  = "policy_verified"
	WalletBootstrapStateRegistered      = "registered"
	WalletBootstrapStateFailed          = "failed"
)
