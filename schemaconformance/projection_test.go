package schemaconformance_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/global-torque/go-common/logger/v2"
	"github.com/global-torque/go-common/orm/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/webdevelop-pro/i-models/evmwalletoperationeffects"
	"github.com/webdevelop-pro/i-models/evmwalletoperations"
	"github.com/webdevelop-pro/i-models/fundnavrecords"
	"github.com/webdevelop-pro/i-models/investments"
	"github.com/webdevelop-pro/i-models/offers"
)

func TestWalletOperationReceiptParticipantsAgainstPostgreSQL(t *testing.T) {
	if os.Getenv("I_MODELS_SCHEMA_TEST") != "1" {
		t.Skip("set I_MODELS_SCHEMA_TEST=1 to run PostgreSQL projection parity")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, schemaDatabaseURL())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(ctx); err != nil {
			t.Errorf("close database: %v", err)
		}
	})
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tx.Rollback(ctx); err != nil && err != pgx.ErrTxClosed {
			t.Errorf("rollback transaction: %v", err)
		}
	})
	repo := transactionRepository{Tx: tx}

	var dataType, nullable string
	err = tx.QueryRow(ctx, `SELECT data_type, is_nullable
		FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'evm_wallet_operations'
			AND column_name = 'receipt_participants'`).Scan(&dataType, &nullable)
	if err != nil || dataType != "jsonb" || nullable != "NO" {
		t.Fatalf("receipt_participants column contract: type=%q nullable=%q err=%v", dataType, nullable, err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO evm_wallet_operations(
			id, chain, wallet_address, token_ticker, token_address, token_decimals,
			amount, amount_raw, type, status, source, submission_status,
			counterparty_address, idempotency_key
		) VALUES (-701004, 'ethereum-sepolia', '0x1111111111111111111111111111111111111111',
			'USDC', '0x2222222222222222222222222222222222222222', 6,
			0, '12345678901234567890123456789012345678901234567890', 'withdrawal', 'submitted', 'platform', 'submitted',
			'0x3333333333333333333333333333333333333333', 'projection-receipt-participants')
	`)
	if err != nil {
		t.Fatalf("insert operation: %v", err)
	}

	type projection struct {
		ID                  int             `db:"id"`
		ReorgCount          int             `db:"reorg_count"`
		ReceiptParticipants json.RawMessage `db:"receipt_participants"`
	}
	read := func(wantGeneration int, wantJSON string) {
		t.Helper()
		value, err := orm.RetrieveOneAs[evmwalletoperations.WalletOperation, projection](ctx, repo, sq.Eq{"id": -701004})
		if err != nil {
			t.Fatalf("retrieve participant projection: %v", err)
		}
		var want any
		if err := json.Unmarshal([]byte(wantJSON), &want); err != nil {
			t.Fatal(err)
		}
		var projected any
		if err := json.Unmarshal(value.ReceiptParticipants, &projected); err != nil {
			t.Fatal(err)
		}
		if value.ID != -701004 || value.ReorgCount != wantGeneration || !reflect.DeepEqual(projected, want) {
			t.Fatalf("participant projection = %#v, want generation=%d json=%s", value, wantGeneration, wantJSON)
		}
	}

	read(0, `{}`)

	const empty = `{"generation":0,"transfers":[]}`
	const populated = `{"generation":1,"transfers":[{"kind":"erc20_transfer","index":0,"asset":"0x2222222222222222222222222222222222222222","from":"0x1111111111111111111111111111111111111111","to":"0x3333333333333333333333333333333333333333","amount_raw":"12345678901234567890123456789012345678901234567890","decimals":6,"occurrence":0}],"reserved":{"operation_id":-701004,"kind":"erc20_transfer","index":0}}`
	for _, step := range []struct {
		generation int
		snapshot   string
	}{{0, empty}, {1, populated}} {
		_, err := tx.Exec(ctx, "UPDATE evm_wallet_operations SET reorg_count = $1, receipt_participants = $2::jsonb WHERE id = $3", step.generation, step.snapshot, -701004)
		if err != nil {
			t.Fatalf("store snapshot: %v", err)
		}
		read(step.generation, step.snapshot)
	}

	rows, err := tx.Query(ctx, "SELECT id, user_id, profile_id, receipt_participants FROM evm_wallet_operations WHERE id = $1", -701004)
	if err != nil {
		t.Fatal(err)
	}
	operation, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByNameLax[evmwalletoperations.WalletOperation])
	if err != nil {
		t.Fatalf("read populated model: %v", err)
	}
	if operation.UserID != nil || operation.ProfileID != nil {
		t.Fatal("operation unexpectedly has owners")
	}
	var tagged, want any
	tagJSON, err := json.Marshal(operation.GetValueByTag("receipt_participants"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(tagJSON, &tagged); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(populated), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tagged, want) {
		t.Fatalf("tag accessor = %s, want %s", tagJSON, populated)
	}
	for _, field := range operation.Fields() {
		if field == "receipt_participants" {
			t.Fatal("default Fields exposed receipt_participants")
		}
	}
	if _, ok := operation.ToJSON()["receipt_participants"]; ok {
		t.Fatal("ToJSON exposed receipt_participants")
	}
	data, err := json.Marshal(operation)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["receipt_participants"]; ok {
		t.Fatal("JSON exposed receipt_participants")
	}
	if _, ok := fields["ReceiptParticipants"]; ok {
		t.Fatal("JSON exposed ReceiptParticipants")
	}
}

func TestWalletOperationUserOpHashAgainstPostgreSQL(t *testing.T) {
	if os.Getenv("I_MODELS_SCHEMA_TEST") != "1" {
		t.Skip("set I_MODELS_SCHEMA_TEST=1 to run PostgreSQL projection parity")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, schemaDatabaseURL())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(ctx); err != nil {
			t.Errorf("close database: %v", err)
		}
	})
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tx.Rollback(ctx); err != nil && err != pgx.ErrTxClosed {
			t.Errorf("rollback transaction: %v", err)
		}
	})
	repo := transactionRepository{Tx: tx}

	insert := func(id int, chain string) {
		t.Helper()
		_, err := tx.Exec(ctx, `
			INSERT INTO evm_wallet_operations(
				id, chain, wallet_address, token_ticker, token_address, token_decimals,
				amount, amount_raw, type, status, source, submission_status,
				counterparty_address, idempotency_key
			) VALUES ($1, $2, '0x1111111111111111111111111111111111111111',
				'USDC', '0x2222222222222222222222222222222222222222', 6,
				0, '0', 'deposit', 'submitted', 'chain', 'submitted',
				'0x2222222222222222222222222222222222222222', $3)
		`, id, chain, "projection-user-op-"+strconv.Itoa(-id))
		if err != nil {
			t.Fatalf("insert operation %d: %v", id, err)
		}
	}
	insert(-701001, "ethereum-sepolia")
	insert(-701002, "ethereum-sepolia")
	insert(-701003, "ethereum")

	const (
		userOpHash = "0xabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcd"
		mixedHash  = "0xABCDEFabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcd"
		outerHash  = "0x1234567890123456789012345678901234567890123456789012345678901234"
	)
	retrieve := func(id int, want string) *evmwalletoperations.WalletOperation {
		t.Helper()
		operation, err := orm.RetrieveOne[evmwalletoperations.WalletOperation](ctx, repo, sq.Eq{"id": id})
		if err != nil {
			t.Fatalf("retrieve operation %d: %v", id, err)
		}
		if got := operation.GetValueByTag("user_op_hash"); got != want {
			t.Fatalf("operation %d user_op_hash = %#v, want %q", id, got, want)
		}
		if operation.UserID != nil || operation.ProfileID != nil {
			t.Fatalf("operation %d unexpectedly has owners", id)
		}
		if _, ok := operation.ToJSON()["user_op_hash"]; ok {
			t.Fatal("ToJSON exposed user_op_hash")
		}
		data, err := json.Marshal(operation)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(data, &fields); err != nil {
			t.Fatal(err)
		}
		if _, ok := fields["user_op_hash"]; ok {
			t.Fatal("JSON exposed user_op_hash")
		}
		return operation
	}

	updated, err := orm.Update[evmwalletoperations.WalletOperation](ctx, repo, sq.Eq{"id": -701001}, map[string]any{"user_op_hash": userOpHash, "tx_hash": outerHash})
	if err != nil || !updated {
		t.Fatalf("store distinct hashes: updated=%t err=%v", updated, err)
	}
	retrieve(-701002, "")
	retrieve(-701003, "")
	operation := retrieve(-701001, userOpHash)
	if operation.TxHash.String != outerHash {
		t.Fatalf("outer hash = %q, want %q", operation.TxHash.String, outerHash)
	}
	updated, err = orm.Update[evmwalletoperations.WalletOperation](ctx, repo, sq.Eq{"id": -701003}, map[string]any{"user_op_hash": mixedHash})
	if err != nil || !updated {
		t.Fatalf("store same hash on different chain: updated=%t err=%v", updated, err)
	}
	retrieve(-701003, mixedHash)

	savepoint, err := tx.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = savepoint.Exec(ctx, "UPDATE evm_wallet_operations SET user_op_hash = $1 WHERE id = $2", mixedHash, -701002)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("case-insensitive same-chain collision error = %v, want unique violation", err)
	}
	if err := savepoint.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	retrieve(-701002, "")
}

type transactionRepository struct {
	pgx.Tx
}

func (transactionRepository) Lg() logger.Logger { return logger.Logger{} }

func TestNativeWalletOperationTypesAgainstPostgreSQL(t *testing.T) {
	if os.Getenv("I_MODELS_SCHEMA_TEST") != "1" {
		t.Skip("set I_MODELS_SCHEMA_TEST=1 to run PostgreSQL projection parity")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, schemaDatabaseURL())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(ctx); err != nil {
			t.Errorf("close database: %v", err)
		}
	})
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tx.Rollback(ctx); err != nil && err != pgx.ErrTxClosed {
			t.Errorf("rollback transaction: %v", err)
		}
	})
	repo := transactionRepository{Tx: tx}
	created, err := orm.Create[evmwalletoperations.WalletOperation](ctx, repo, map[string]any{
		"chain": "ethereum-sepolia", "wallet_address": "0x1111111111111111111111111111111111111111",
		"token_ticker": "USDC", "token_address": "0x2222222222222222222222222222222222222222",
		"token_decimals": 6, "amount": 0, "amount_raw": "0", "type": "deposit",
		"status": "submitted", "source": "chain", "submission_status": "submitted",
		"counterparty_address": "0x2222222222222222222222222222222222222222",
		"idempotency_key":      "projection-native-types",
	})
	if err != nil {
		t.Fatalf("create operation with omitted fields: %v", err)
	}
	read := func(t *testing.T) *evmwalletoperations.WalletOperation {
		t.Helper()
		result, err := orm.RetrieveOne[evmwalletoperations.WalletOperation](ctx, repo, sq.Eq{"id": created.ID})
		if err != nil {
			t.Fatalf("retrieve operation: %v", err)
		}
		return result
	}
	initial := read(t)
	if !initial.CreatedAt.Valid || initial.CreatedAt.InfinityModifier != pgtype.Finite ||
		initial.BlockTimestamp.Valid || !initial.TxHash.Valid || initial.TxHash.String != "" {
		t.Fatalf("omitted fields did not preserve database defaults and null: %#v", initial)
	}

	finite := time.Date(2024, 6, 1, 12, 34, 56, 123000000, time.UTC)
	for _, tc := range []struct {
		name  string
		value pgtype.Timestamptz
	}{
		{"finite", pgtype.Timestamptz{Time: finite, Valid: true}},
		{"positive infinity", pgtype.Timestamptz{InfinityModifier: pgtype.Infinity, Valid: true}},
		{"negative infinity", pgtype.Timestamptz{InfinityModifier: pgtype.NegativeInfinity, Valid: true}},
		{"null", pgtype.Timestamptz{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			updated, err := orm.Update[evmwalletoperations.WalletOperation](ctx, repo, sq.Eq{"id": created.ID}, map[string]any{"block_timestamp": tc.value})
			if err != nil || !updated {
				t.Fatalf("write timestamp: updated=%t err=%v", updated, err)
			}
			got := read(t).BlockTimestamp
			if got.Valid != tc.value.Valid || got.InfinityModifier != tc.value.InfinityModifier ||
				(got.Valid && got.InfinityModifier == pgtype.Finite && !got.Time.Equal(tc.value.Time)) {
				t.Fatalf("timestamp = %#v, want %#v", got, tc.value)
			}
		})
	}
	for _, value := range []pgtype.Text{{String: "0xabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcdefabcd", Valid: true}, {String: "", Valid: true}} {
		updated, err := orm.Update[evmwalletoperations.WalletOperation](ctx, repo, sq.Eq{"id": created.ID}, map[string]any{"tx_hash": value})
		if err != nil || !updated {
			t.Fatalf("write text %#v: updated=%t err=%v", value, updated, err)
		}
		if got := read(t).TxHash; got != value {
			t.Fatalf("text = %#v, want %#v", got, value)
		}
	}
	_, err = orm.Update[evmwalletoperations.WalletOperation](ctx, repo, sq.Eq{"id": created.ID}, map[string]any{"tx_hash": pgtype.Text{}})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23502" {
		t.Fatalf("invalid text error = %v, want not-null violation", err)
	}
	if pgErr.ColumnName != "" && pgErr.ColumnName != "tx_hash" {
		t.Fatalf("invalid text violated column %q, want tx_hash", pgErr.ColumnName)
	}
}

type offerProjection struct {
	ID                    int                `db:"id"`
	Status                string             `db:"status"`
	Data                  map[string]any     `db:"data"`
	InvestorEligibility   []string           `db:"investor_eligibility"`
	MarketedJurisdictions []string           `db:"marketed_jurisdictions"`
	RiskDisclosures       string             `db:"risk_disclosures"`
	StartAt               pgtype.Timestamptz `db:"start_at"`
	MinInvestment         string             `db:"min_investment"`
	TotalShares           string             `db:"total_shares"`
	PricePerShare         string             `db:"price_per_share"`
	DataRoomGroupID       *int               `db:"data_room_group_id"`
	FundStructure         string             `db:"fund_structure"`
}

func TestOfferProjectionAgainstPostgreSQL(t *testing.T) {
	if os.Getenv("I_MODELS_SCHEMA_TEST") != "1" {
		t.Skip("set I_MODELS_SCHEMA_TEST=1 to run PostgreSQL projection parity")
	}

	ctx := context.Background()
	conn, err := pgx.Connect(ctx, schemaDatabaseURL())
	if err != nil {
		t.Fatalf("connect to projection database: %v", err)
	}
	t.Cleanup(func() {
		if err := conn.Close(ctx); err != nil {
			t.Errorf("close projection database: %v", err)
		}
	})

	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatalf("begin projection transaction: %v", err)
	}
	t.Cleanup(func() {
		if err := tx.Rollback(ctx); err != nil && err != pgx.ErrTxClosed {
			t.Errorf("rollback projection transaction: %v", err)
		}
	})
	repo := transactionRepository{Tx: tx}

	var userID int
	err = tx.QueryRow(ctx, `
		INSERT INTO user_users(id, password, email, first_name, last_name, identity_id)
		VALUES (-700001, '', 'projection@example.test', 'Projection', 'Test', 'projection-schema-test')
		RETURNING id
	`).Scan(&userID)
	if err != nil {
		t.Fatalf("insert projection user: %v", err)
	}

	var offerID int
	err = tx.QueryRow(ctx, `
		INSERT INTO offer_offers(
			user_id, name, slug, min_investment, status, data, investor_eligibility,
			marketed_jurisdictions, risk_disclosures, start_at, total_shares, price_per_share
		) VALUES (
			$1, $2, $3, $4, $5, $6::jsonb, $7::jsonb, $8::jsonb, $9, NULL, $10, $11
		) RETURNING id
	`,
		userID,
		"Projection offer",
		"projection-offer",
		"0.000000000000000001",
		"legal_review",
		`{"nc_stamping_text":"Stamped \"quoted\" ✓"}`,
		`["accredited","qualified_investor"]`,
		`["US","EU"]`,
		"Risk disclosure with Unicode ✓",
		125.25,
		2.5,
	).Scan(&offerID)
	if err != nil {
		t.Fatalf("insert projection offer: %v", err)
	}

	projection, err := orm.RetrieveOneAs[offers.OfferOffer, offerProjection](
		ctx,
		repo,
		sq.Eq{"id": offerID},
	)
	if err != nil {
		t.Fatalf("retrieve offer projection: %v", err)
	}
	if projection.Status != "legal_review" || projection.StartAt.Valid {
		t.Fatalf("unexpected enum or nullable timestamp: %#v", projection)
	}
	if len(projection.InvestorEligibility) != 2 || len(projection.MarketedJurisdictions) != 2 {
		t.Fatalf("unexpected JSON arrays: %#v", projection)
	}
	if projection.Data["nc_stamping_text"] != "Stamped \"quoted\" ✓" {
		t.Fatalf("unexpected JSON data: %#v", projection.Data)
	}
	if projection.RiskDisclosures != "Risk disclosure with Unicode ✓" {
		t.Fatalf("unexpected risk disclosure: %q", projection.RiskDisclosures)
	}
	if projection.MinInvestment != "0.000000000000000001" ||
		projection.TotalShares != "125.250000000000000000" ||
		projection.PricePerShare != "2.500000000000000000" {
		t.Fatalf(
			"fractional offer values did not retain exact PostgreSQL decimals: minimum=%q shares=%q price=%q",
			projection.MinInvestment,
			projection.TotalShares,
			projection.PricePerShare,
		)
	}
	if projection.FundStructure != "open_ended" {
		t.Fatalf("unexpected default fund structure: %q", projection.FundStructure)
	}
	if projection.DataRoomGroupID != nil {
		t.Fatalf("legacy offer unexpectedly has data-room binding: %v", *projection.DataRoomGroupID)
	}

	empty, err := orm.RetrieveAllAs[offers.OfferOffer, offerProjection](
		ctx,
		repo,
		sq.Eq{"id": -1},
	)
	if err != nil {
		t.Fatalf("retrieve empty offer projections: %v", err)
	}
	if empty == nil || len(empty) != 0 {
		t.Fatalf("expected non-nil empty projections, got %#v", empty)
	}

	var profileID int
	err = tx.QueryRow(ctx, `
		INSERT INTO investment_profiles(id, user_id)
		VALUES (-700001, $1)
		RETURNING id
	`, userID).Scan(&profileID)
	if err != nil {
		t.Fatalf("insert projection profile: %v", err)
	}

	var investmentID int
	err = tx.QueryRow(ctx, `
		INSERT INTO investment_investments(
			id, user_id, created_by, offer_id, profile_id, amount, price_per_share,
			number_of_shares
		) VALUES (
			-700001, $1, $1, $2, $3, 123.456789, 2.5, 49.3827156
		)
		RETURNING id
	`, userID, offerID, profileID).Scan(&investmentID)
	if err != nil {
		t.Fatalf("insert projection investment: %v", err)
	}

	investment, err := orm.RetrieveOne[
		investments.InvestmentInvestment,
		*investments.InvestmentInvestment,
	](ctx, repo, sq.Eq{"id": investmentID})
	if err != nil {
		t.Fatalf("retrieve investment projection: %v", err)
	}
	if investment.VaultStatus != investments.VaultStatusNotStarted {
		t.Fatalf("omitted vault_status projected as %q, want not_started", investment.VaultStatus)
	}
	if investment.CreatedBy != userID ||
		investment.Amount == nil ||
		*investment.Amount != "123.456789000000000000" ||
		investment.PricePerShare != "2.500000000000000000" ||
		investment.NumberOfShares == nil ||
		*investment.NumberOfShares != "49.382715600000000000" {
		t.Fatalf(
			"investment decimals were not projected exactly: amount=%v price=%q shares=%v",
			investment.Amount,
			investment.PricePerShare,
			investment.NumberOfShares,
		)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO investment_investments(
			id, user_id, created_by, offer_id, profile_id, amount, price_per_share,
			number_of_shares
		) VALUES (
			-700002, $1, $1, $2, $3, 123.456789, 2.5, NULL
		)
	`, userID, offerID, profileID)
	if err != nil {
		t.Fatalf("insert unpriced projection investment: %v", err)
	}
	unpricedInvestment, err := orm.RetrieveOne[
		investments.InvestmentInvestment,
		*investments.InvestmentInvestment,
	](ctx, repo, sq.Eq{"id": -700002})
	if err != nil {
		t.Fatalf("retrieve unpriced investment projection: %v", err)
	}
	if unpricedInvestment.NumberOfShares != nil {
		t.Fatalf("unpriced investment shares = %q, want nil", *unpricedInvestment.NumberOfShares)
	}

	const externalStrategyAssetsRaw = "12345678901234567890123456789012345678901234567890"
	var navID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO fund_nav_records(
			id, offer_id, nav, recorded_at, external_strategy_assets_raw
		) VALUES (
			-700001, $1, 1.234567890123456789, clock_timestamp(), $2
		)
		RETURNING id
	`, offerID, externalStrategyAssetsRaw).Scan(&navID)
	if err != nil {
		t.Fatalf("insert projection NAV: %v", err)
	}

	nav, err := orm.RetrieveOne[
		fundnavrecords.FundNAVRecord,
		*fundnavrecords.FundNAVRecord,
	](ctx, repo, sq.Eq{"id": navID})
	if err != nil {
		t.Fatalf("retrieve NAV projection: %v", err)
	}
	if nav.NAV != "1.234567890123456789" ||
		nav.ExternalStrategyAssetsRaw != externalStrategyAssetsRaw {
		t.Fatalf(
			"NAV values were not projected exactly: nav=%q strategy=%q",
			nav.NAV,
			nav.ExternalStrategyAssetsRaw,
		)
	}

	const claimableSharesRaw = "9876543210987654321098765432109876543210"
	var redemptionID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO investment_redemptions(
			id, offer_id, profile_id, investment_id, vault_request_origin,
			idempotency_key, share_amount_raw, claimable_assets_raw,
			claimable_shares_raw, claimable_at
		) VALUES (
			-700001, $1, $2, $3, 'chain',
			'projection-redemption', $4, 0, $4, clock_timestamp()
		)
		RETURNING id
	`, offerID, profileID, investmentID, claimableSharesRaw).Scan(&redemptionID)
	if err != nil {
		t.Fatalf("insert projection redemption: %v", err)
	}

	redemption, err := orm.RetrieveOne[
		investments.InvestmentRedemption,
		*investments.InvestmentRedemption,
	](ctx, repo, sq.Eq{"id": redemptionID})
	if err != nil {
		t.Fatalf("retrieve redemption projection: %v", err)
	}
	if redemption.ShareAmountRaw != claimableSharesRaw ||
		redemption.ClaimableSharesRaw != claimableSharesRaw ||
		redemption.ClaimableAssetsRaw != "0" {
		t.Fatalf(
			"redemption exact/share-derived Claimable projection mismatch: %#v",
			redemption,
		)
	}

	const (
		scopedCallSignature = "0xdcd240c0b26ed449aae1a951dc6b5047eda64e79ebeea2186944a090f1fd3c8f"
		scopedCallDigest    = "0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		executorTopic       = "0x0000000000000000000000001111111111111111111111111111111111111111"
		targetTopic         = "0x0000000000000000000000002222222222222222222222222222222222222222"
		executorAddress     = "0x1111111111111111111111111111111111111111"
		targetAddress       = "0x2222222222222222222222222222222222222222"
		zeroValueData       = "0x0000000000000000000000000000000000000000000000000000000000000000"
	)
	var operationID int
	err = tx.QueryRow(ctx, `
		INSERT INTO evm_wallet_operations(
			id, user_id, profile_id, chain, wallet_address, token_ticker,
			token_address, token_decimals, amount, amount_raw, type, status,
			source, submission_status, counterparty_address, reorg_count,
			idempotency_key, transaction_from_address
		) VALUES (
			-700001, $1, $2, 'ethereum-sepolia', $3, 'USDC',
			$4, 6, 0, '0', 'deposit', 'submitted',
			'chain', 'submitted', $4, 3, 'projection-scoped-call', $3
		)
		RETURNING id
	`, userID, profileID, executorAddress, targetAddress).Scan(&operationID)
	if err != nil {
		t.Fatalf("insert ScopedCallExecuted parent operation: %v", err)
	}

	operation, err := orm.RetrieveOne[
		evmwalletoperations.WalletOperation,
		*evmwalletoperations.WalletOperation,
	](ctx, repo, sq.Eq{"id": operationID})
	if err != nil {
		t.Fatalf("retrieve transaction sender projection: %v", err)
	}
	if operation.TransactionFromAddress == nil ||
		*operation.TransactionFromAddress != executorAddress {
		t.Fatalf(
			"transaction sender did not project exactly: %#v",
			operation.TransactionFromAddress,
		)
	}
	if operation.LogicalAction != nil {
		t.Fatalf("unset logical action = %q, want nil", *operation.LogicalAction)
	}

	updated, err := orm.Update[evmwalletoperations.WalletOperation](
		ctx, repo, sq.Eq{"id": operationID}, map[string]any{"logical_action": "transfer"},
	)
	if err != nil || !updated {
		t.Fatalf("store logical action: updated=%t, err=%v", updated, err)
	}
	operation, err = orm.RetrieveOne[evmwalletoperations.WalletOperation](ctx, repo, sq.Eq{"id": operationID})
	if err != nil {
		t.Fatalf("retrieve stored logical action: %v", err)
	}
	if operation.LogicalAction == nil || *operation.LogicalAction != "transfer" {
		t.Fatalf("stored logical action = %v, want transfer", operation.LogicalAction)
	}

	var effectID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO evm_wallet_operation_effects(
			id, operation_id, chain, effect_kind, effect_index,
			wallet_address, contract_address, event_signature, event_topics,
			event_data, subject_address, receipt_generation, canonical
		) VALUES (
			-700001, $1, 'ethereum-sepolia', 'contract_event', 17,
			$2, $2, $3::text, jsonb_build_array(
				$3::text, $4::text, $5::text, $6::text
			),
			$7, $2, 3, true
		)
		RETURNING id
	`,
		operationID,
		executorAddress,
		scopedCallSignature,
		scopedCallDigest,
		executorTopic,
		targetTopic,
		zeroValueData,
	).Scan(&effectID)
	if err != nil {
		t.Fatalf("insert ScopedCallExecuted effect: %v", err)
	}

	effect, err := orm.RetrieveOne[
		evmwalletoperationeffects.WalletOperationEffect,
		*evmwalletoperationeffects.WalletOperationEffect,
	](ctx, repo, sq.Eq{"id": effectID})
	if err != nil {
		t.Fatalf("retrieve ScopedCallExecuted effect: %v", err)
	}
	topicsJSON, err := json.Marshal(effect.EventTopics)
	if err != nil {
		t.Fatalf("marshal projected ScopedCallExecuted topics: %v", err)
	}
	wantTopicsJSON := `["` + scopedCallSignature + `","` + scopedCallDigest +
		`","` + executorTopic + `","` + targetTopic + `"]`
	if effect.EffectIndex != 17 ||
		effect.ReceiptGeneration != 3 ||
		!effect.Canonical ||
		effect.EventSignature == nil ||
		*effect.EventSignature != scopedCallSignature ||
		effect.EventData == nil ||
		*effect.EventData != zeroValueData ||
		string(topicsJSON) != wantTopicsJSON {
		t.Fatalf(
			"ScopedCallExecuted evidence did not project exactly: effect=%#v topics=%s",
			effect,
			topicsJSON,
		)
	}

	assertReviewHold := func(id int64, want bool) {
		t.Helper()
		projected, err := orm.RetrieveOne[evmwalletoperationeffects.WalletOperationEffect](ctx, repo, sq.Eq{"id": id})
		if err != nil {
			t.Fatalf("retrieve effect %d: %v", id, err)
		}
		if got, ok := projected.ToJSON()["request_review_hold"].(bool); !ok || got != want {
			t.Errorf("effect %d ToJSON request_review_hold = %#v, want %t", id, projected.ToJSON()["request_review_hold"], want)
		}
		data, err := json.Marshal(projected)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]any
		if err := json.Unmarshal(data, &fields); err != nil {
			t.Fatal(err)
		}
		if got, ok := fields["request_review_hold"].(bool); !ok || got != want {
			t.Errorf("effect %d JSON request_review_hold = %#v, want %t", id, fields["request_review_hold"], want)
		}
	}
	var defaultHold bool
	if err := tx.QueryRow(ctx, "SELECT request_review_hold FROM evm_wallet_operation_effects WHERE id = $1", effectID).Scan(&defaultHold); err != nil {
		t.Fatalf("read default request review hold: %v", err)
	}
	if defaultHold {
		t.Fatal("default request review hold is true, want false")
	}
	assertReviewHold(effectID, false)

	var requestOperationID int
	err = tx.QueryRow(ctx, `
		INSERT INTO evm_wallet_operations(
			id, user_id, profile_id, chain, wallet_address, token_ticker,
			token_address, token_decimals, amount, amount_raw, type, status,
			source, submission_status, counterparty_address, idempotency_key,
			tx_hash, block_number, block_timestamp, receipt_block_hash, reorg_count
		) VALUES (
			-700002, $1, $2, 'ethereum-sepolia', $3, 'USDC',
			$4, 6, 1, '1000000', 'deposit', 'confirmed',
			'chain', 'confirmed', $4, 'projection-held-request',
			'0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
			123, clock_timestamp(),
			'0xbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb', 3
		) RETURNING id
	`, userID, profileID, executorAddress, targetAddress).Scan(&requestOperationID)
	if err != nil {
		t.Fatalf("insert confirmed DepositRequest parent: %v", err)
	}

	var requestEffectID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO evm_wallet_operation_effects(
			id, operation_id, chain, effect_kind, effect_index, wallet_address,
			contract_address, event_signature, event_topics, event_data,
			event_assets_raw, subject_address, receipt_generation, canonical, request_review_hold
		) VALUES (
			-700002, $1, 'ethereum-sepolia', 'contract_event', 18, $2,
			$3, $4::text, jsonb_build_array($4::text, $5::text, $5::text, $6::text),
			$7, '1000000', $2, 3, true, true
		) RETURNING id
	`, requestOperationID, executorAddress, targetAddress,
		"0xbb58420bb8ce44e11b84e214cc0de10ce5e7c24d0355b2815c3d758b514cae72",
		executorTopic, zeroValueData,
		executorTopic+"00000000000000000000000000000000000000000000000000000000000f4240").Scan(&requestEffectID)
	if err != nil {
		t.Fatalf("insert held DepositRequest effect: %v", err)
	}
	assertReviewHold(requestEffectID, true)
}
