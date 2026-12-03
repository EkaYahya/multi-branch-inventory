package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

const (
	testWarehouse = 1
	testJakarta   = 2
	testBandung   = 3
	testProduct   = 1
)

type pgFixture struct {
	db      *sql.DB
	schema  string
	handler http.Handler
}

type pgAccount struct {
	Token string
	User  struct {
		ID int64
	}
}

type pgResponse struct {
	status int
	body   string
}

type pgTransfer struct {
	ID            int64
	Reference     string
	Status        string
	DestinationID int64 `json:"destination_id"`
}

type pgDetail struct {
	Transfer  pgTransfer
	History   []pgHistory
	Mutations []pgMutation
}

type pgHistory struct {
	Status    string
	UserID    int64     `json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
}

type pgMovement struct {
	Kind          string
	LocationID    int64 `json:"location_id"`
	UserID        int64 `json:"user_id"`
	Quantity      int64
	PhysicalDelta int64 `json:"physical_delta"`
	ReservedDelta int64 `json:"reserved_delta"`
}

type pgMutation struct {
	pgMovement
	ProductID         int64     `json:"product_id"`
	TransferID        int64     `json:"transfer_id"`
	TransferReference string    `json:"transfer_reference"`
	CreatedAt         time.Time `json:"created_at"`
}

func newPGFixture(t *testing.T) pgFixture {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse test PostgreSQL connection: %v", err)
	}
	setupDB := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { _ = setupDB.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var suffix [12]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		t.Fatalf("generate test schema name: %v", err)
	}
	schema := fmt.Sprintf("inventory_test_%x", suffix)
	schemaSQL := pgx.Identifier{schema}.Sanitize()
	if _, err := setupDB.ExecContext(ctx, "CREATE SCHEMA "+schemaSQL); err != nil {
		t.Fatalf("create isolated PostgreSQL schema: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		if _, err := setupDB.ExecContext(cleanupCtx, "DROP SCHEMA "+schemaSQL+" CASCADE"); err != nil {
			t.Errorf("remove isolated PostgreSQL schema: %v", err)
		}
	})

	appConfig := cfg.Copy()
	appConfig.RuntimeParams["search_path"] = schema
	appConfig.RuntimeParams["application_name"] = schema
	db := stdlib.OpenDB(*appConfig)
	t.Cleanup(func() { _ = db.Close() })
	if err := migrate(ctx, db); err != nil {
		t.Fatalf("apply migrations in test schema: %v", err)
	}
	if err := seed(ctx, db); err != nil {
		t.Fatalf("seed test schema: %v", err)
	}
	return pgFixture{
		db:      db,
		schema:  schema,
		handler: newServer(db, "inventory-integration-test-secret"),
	}
}

func (f pgFixture) request(method, path, token, payload string) pgResponse {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	request := httptest.NewRequest(method, path, strings.NewReader(payload)).WithContext(ctx)
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	f.handler.ServeHTTP(recorder, request)
	return pgResponse{status: recorder.Code, body: recorder.Body.String()}
}

func (f pgFixture) postTogether(token string, paths ...string) <-chan pgResponse {
	start := make(chan struct{})
	responses := make(chan pgResponse, len(paths))
	for _, path := range paths {
		go func(path string) {
			<-start
			responses <- f.request(http.MethodPost, path, token, "")
		}(path)
	}
	close(start)
	return responses
}

func (f pgFixture) login(t *testing.T, email string) pgAccount {
	t.Helper()
	var account pgAccount
	payload := fmt.Sprintf(`{"email":%q,"password":"Demo123!"}`, email)
	assertPGResponse(t, f.request(http.MethodPost, "/api/auth/login", "", payload), http.StatusOK, &account)
	if account.Token == "" || account.User.ID == 0 {
		t.Fatalf("expected an authenticated demo user for %s, got %+v", email, account.User)
	}
	return account
}

func (f pgFixture) create(t *testing.T, account pgAccount, quantity int) pgTransfer {
	t.Helper()
	payload := fmt.Sprintf(`{"note":"Verifikasi integrasi","items":[{"product_id":%d,"quantity":%d}]}`, testProduct, quantity)
	return f.createRequest(t, account, payload)
}

func (f pgFixture) createRequest(t *testing.T, account pgAccount, payload string) pgTransfer {
	t.Helper()
	var response struct{ Transfer pgTransfer }
	assertPGResponse(t, f.request(http.MethodPost, "/api/transfers", account.Token, payload), http.StatusCreated, &response)
	if response.Transfer.ID == 0 || response.Transfer.Reference == "" || response.Transfer.Status != "requested" {
		t.Fatalf("unexpected new transfer: %+v", response.Transfer)
	}
	return response.Transfer
}

func (f pgFixture) detail(t *testing.T, token string, id int64) pgDetail {
	t.Helper()
	var detail pgDetail
	assertPGResponse(t, f.request(http.MethodGet, testTransferPath(id), token, ""), http.StatusOK, &detail)
	return detail
}

func (f pgFixture) action(t *testing.T, token string, id int64, action, wantStatus string) pgDetail {
	t.Helper()
	var detail pgDetail
	assertPGResponse(t, f.request(http.MethodPost, testTransferPath(id)+"/"+action, token, ""), http.StatusOK, &detail)
	assertPGStatus(t, detail, id, wantStatus)
	return detail
}

func (f pgFixture) stock(t *testing.T, location int) (int, int) {
	t.Helper()
	var physical, reserved int
	err := f.db.QueryRow(
		"SELECT physical, reserved FROM stock WHERE location_id = $1 AND product_id = $2",
		location, testProduct,
	).Scan(&physical, &reserved)
	if err != nil {
		t.Fatalf("read stock at location %d: %v", location, err)
	}
	return physical, reserved
}

func (f pgFixture) assertStock(t *testing.T, location, physical, reserved int) {
	t.Helper()
	gotPhysical, gotReserved := f.stock(t, location)
	if gotPhysical != physical || gotReserved != reserved {
		t.Fatalf("location %d stock is physical=%d, reserved=%d, want physical=%d, reserved=%d",
			location, gotPhysical, gotReserved, physical, reserved)
	}
}

// A held stock row lets both approvals reach the database before either can reserve it.
func (f pgFixture) approveTogether(t *testing.T, token string, first, second int64) (pgResponse, pgResponse) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	gate, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("start stock lock: %v", err)
	}
	defer gate.Rollback()
	var physical int
	err = gate.QueryRowContext(ctx,
		"SELECT physical FROM stock WHERE location_id = $1 AND product_id = $2 FOR UPDATE",
		testWarehouse, testProduct,
	).Scan(&physical)
	if err != nil {
		t.Fatalf("lock last stock: %v", err)
	}

	responses := f.postTogether(token, testTransferPath(first)+"/approve", testTransferPath(second)+"/approve")
	ticker := time.NewTicker(15 * time.Millisecond)
	defer ticker.Stop()
	var waiting int
	for waiting < 2 {
		err = f.db.QueryRowContext(ctx, `
			SELECT count(*) FROM pg_stat_activity
			WHERE application_name = $1 AND wait_event_type = 'Lock'
		`, f.schema).Scan(&waiting)
		if err != nil || waiting >= 2 {
			break
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	unlockErr := gate.Rollback()
	a, b := <-responses, <-responses
	if err != nil {
		t.Fatalf("wait for both approvals to reach the stock lock: %v. Responses: %d %s / %d %s",
			err, a.status, a.body, b.status, b.body)
	}
	if unlockErr != nil {
		t.Fatalf("release stock lock: %v", unlockErr)
	}
	return a, b
}

func testTransferPath(id int64) string {
	return fmt.Sprintf("/api/transfers/%d", id)
}

func assertPGResponse(t *testing.T, got pgResponse, wantStatus int, destination any) {
	t.Helper()
	if got.status != wantStatus {
		t.Fatalf("HTTP status %d, want %d, body: %s", got.status, wantStatus, got.body)
	}
	if destination != nil {
		if err := json.Unmarshal([]byte(got.body), destination); err != nil {
			t.Fatalf("decode HTTP body: %v, body: %s", err, got.body)
		}
	}
}

func assertPGStatus(t *testing.T, detail pgDetail, id int64, status string) {
	t.Helper()
	if detail.Transfer.ID != id || detail.Transfer.Status != status {
		t.Fatalf("got transfer %d with status %q, want transfer %d with status %q",
			detail.Transfer.ID, detail.Transfer.Status, id, status)
	}
}

func assertPGHistory(t *testing.T, detail pgDetail, want ...pgHistory) {
	t.Helper()
	if len(detail.History) != len(want) {
		t.Fatalf("history for transfer %d has %d entries, want %d: %+v",
			detail.Transfer.ID, len(detail.History), len(want), detail.History)
	}
	for i, event := range detail.History {
		if event.Status != want[i].Status || event.UserID != want[i].UserID || event.CreatedAt.IsZero() {
			t.Errorf("history entry %d is %+v, want status %q, user %d and a timestamp",
				i, event, want[i].Status, want[i].UserID)
		}
		if i > 0 && event.CreatedAt.Before(detail.History[i-1].CreatedAt) {
			t.Errorf("history is out of order: %+v", detail.History)
		}
	}
}

func assertPGMutations(t *testing.T, detail pgDetail, want ...pgMovement) {
	t.Helper()
	if len(detail.Mutations) != len(want) {
		t.Fatalf("transfer %d has %d stock mutations, want %d: %+v",
			detail.Transfer.ID, len(detail.Mutations), len(want), detail.Mutations)
	}
	for i, mutation := range detail.Mutations {
		if mutation.pgMovement != want[i] || mutation.ProductID != testProduct ||
			mutation.TransferID != detail.Transfer.ID || mutation.TransferReference != detail.Transfer.Reference ||
			mutation.CreatedAt.IsZero() {
			t.Errorf("mutation %d is %+v, want %+v for product %d and transfer %d (%s) with a timestamp",
				i, mutation, want[i], testProduct, detail.Transfer.ID, detail.Transfer.Reference)
		}
	}
}

func TestPostgresConcurrentApprovalReservesLastUnitOnce(t *testing.T) {
	f := newPGFixture(t)
	warehouse := f.login(t, "gudang@demo.local")
	jakarta := f.login(t, "jakarta@demo.local")
	bandung := f.login(t, "bandung@demo.local")
	result, err := f.db.Exec(
		"UPDATE stock SET physical = 1, reserved = 0 WHERE location_id = $1 AND product_id = $2",
		testWarehouse, testProduct,
	)
	if err != nil {
		t.Fatalf("set warehouse stock to one unit: %v", err)
	}
	if affected, err := result.RowsAffected(); err != nil || affected != 1 {
		t.Fatalf("expected one seeded warehouse stock row, affected %d: %v", affected, err)
	}
	first := f.create(t, jakarta, 1)
	second := f.create(t, bandung, 1)

	approvedResponse, failedResponse := f.approveTogether(t, warehouse.Token, first.ID, second.ID)
	if failedResponse.status == http.StatusOK {
		approvedResponse, failedResponse = failedResponse, approvedResponse
	}
	var approved pgDetail
	assertPGResponse(t, approvedResponse, http.StatusOK, &approved)
	var failure struct{ Code, Message string }
	assertPGResponse(t, failedResponse, http.StatusConflict, &failure)
	if failure.Code != "insufficient_stock" || !strings.Contains(strings.ToLower(failure.Message), "stok tidak cukup") {
		t.Errorf("unexpected shortage error: %+v", failure)
	}

	winner, loser := first.ID, second.ID
	winnerUser, loserUser := jakarta.User.ID, bandung.User.ID
	if approved.Transfer.ID == second.ID {
		winner, loser = loser, winner
		winnerUser, loserUser = loserUser, winnerUser
	}
	assertPGStatus(t, approved, winner, "approved")
	f.assertStock(t, testWarehouse, 1, 1)
	approved = f.detail(t, warehouse.Token, winner)
	assertPGStatus(t, approved, winner, "approved")
	assertPGHistory(t, approved,
		pgHistory{Status: "requested", UserID: winnerUser},
		pgHistory{Status: "approved", UserID: warehouse.User.ID},
	)
	assertPGMutations(t, approved, pgMovement{
		Kind: "reserve", LocationID: testWarehouse, UserID: warehouse.User.ID,
		Quantity: 1, ReservedDelta: 1,
	})
	rejected := f.detail(t, warehouse.Token, loser)
	assertPGStatus(t, rejected, loser, "requested")
	assertPGHistory(t, rejected, pgHistory{Status: "requested", UserID: loserUser})
	assertPGMutations(t, rejected)
}

func TestPostgresShipmentAndReceiptAreIdempotent(t *testing.T) {
	f := newPGFixture(t)
	warehouse := f.login(t, "gudang@demo.local")
	jakarta := f.login(t, "jakarta@demo.local")
	const quantity = 2
	centerPhysical, centerReserved := f.stock(t, testWarehouse)
	branchPhysical, branchReserved := f.stock(t, testJakarta)
	transfer := f.create(t, jakarta, quantity)
	f.action(t, warehouse.Token, transfer.ID, "approve", "approved")
	f.assertStock(t, testWarehouse, centerPhysical, centerReserved+quantity)
	f.action(t, warehouse.Token, transfer.ID, "ship", "shipped")
	f.action(t, warehouse.Token, transfer.ID, "ship", "shipped")
	f.assertStock(t, testWarehouse, centerPhysical-quantity, centerReserved)
	f.assertStock(t, testJakarta, branchPhysical, branchReserved)

	receivePath := testTransferPath(transfer.ID) + "/receive"
	replies := f.postTogether(jakarta.Token, receivePath, receivePath)
	for range 2 {
		var detail pgDetail
		assertPGResponse(t, <-replies, http.StatusOK, &detail)
		assertPGStatus(t, detail, transfer.ID, "received")
	}
	f.action(t, jakarta.Token, transfer.ID, "receive", "received")
	f.action(t, warehouse.Token, transfer.ID, "ship", "received")
	f.assertStock(t, testWarehouse, centerPhysical-quantity, centerReserved)
	f.assertStock(t, testJakarta, branchPhysical+quantity, branchReserved)

	detail := f.detail(t, jakarta.Token, transfer.ID)
	assertPGHistory(t, detail,
		pgHistory{Status: "requested", UserID: jakarta.User.ID},
		pgHistory{Status: "approved", UserID: warehouse.User.ID},
		pgHistory{Status: "shipped", UserID: warehouse.User.ID},
		pgHistory{Status: "received", UserID: jakarta.User.ID},
	)
	assertPGMutations(t, detail,
		pgMovement{Kind: "reserve", LocationID: testWarehouse, UserID: warehouse.User.ID, Quantity: quantity, ReservedDelta: quantity},
		pgMovement{Kind: "ship", LocationID: testWarehouse, UserID: warehouse.User.ID, Quantity: quantity, PhysicalDelta: -quantity, ReservedDelta: -quantity},
		pgMovement{Kind: "receive", LocationID: testJakarta, UserID: jakarta.User.ID, Quantity: quantity, PhysicalDelta: quantity},
	)
}

func TestPostgresApprovalRollsBackAllItemsOnShortage(t *testing.T) {
	f := newPGFixture(t)
	warehouse := f.login(t, "gudang@demo.local")
	jakarta := f.login(t, "jakarta@demo.local")
	centerPhysical, centerReserved := f.stock(t, testWarehouse)
	const unavailableProduct = 2
	if _, err := f.db.Exec(
		"UPDATE stock SET physical = reserved WHERE location_id = $1 AND product_id = $2",
		testWarehouse, unavailableProduct,
	); err != nil {
		t.Fatalf("make the second item unavailable: %v", err)
	}
	payload := fmt.Sprintf(`{"items":[{"product_id":%d,"quantity":1},{"product_id":%d,"quantity":1}]}`, testProduct, unavailableProduct)
	transfer := f.createRequest(t, jakarta, payload)

	var failure struct{ Code string }
	assertPGResponse(t, f.request(http.MethodPost, testTransferPath(transfer.ID)+"/approve", warehouse.Token, ""), http.StatusConflict, &failure)
	if failure.Code != "insufficient_stock" {
		t.Errorf("unexpected error code: %q", failure.Code)
	}
	f.assertStock(t, testWarehouse, centerPhysical, centerReserved)
	detail := f.detail(t, warehouse.Token, transfer.ID)
	assertPGStatus(t, detail, transfer.ID, "requested")
	assertPGHistory(t, detail, pgHistory{Status: "requested", UserID: jakarta.User.ID})
	assertPGMutations(t, detail)
}

func TestPostgresCancellationReleasesReservedStock(t *testing.T) {
	f := newPGFixture(t)
	warehouse := f.login(t, "gudang@demo.local")
	jakarta := f.login(t, "jakarta@demo.local")
	bandung := f.login(t, "bandung@demo.local")
	const quantity = 3
	initialPhysical, initialReserved := f.stock(t, testWarehouse)
	transfer := f.create(t, jakarta, quantity)
	f.action(t, warehouse.Token, transfer.ID, "approve", "approved")
	f.assertStock(t, testWarehouse, initialPhysical, initialReserved+quantity)
	f.action(t, warehouse.Token, transfer.ID, "cancel", "cancelled")
	f.assertStock(t, testWarehouse, initialPhysical, initialReserved)
	detail := f.detail(t, jakarta.Token, transfer.ID)
	assertPGStatus(t, detail, transfer.ID, "cancelled")
	assertPGHistory(t, detail,
		pgHistory{Status: "requested", UserID: jakarta.User.ID},
		pgHistory{Status: "approved", UserID: warehouse.User.ID},
		pgHistory{Status: "cancelled", UserID: warehouse.User.ID},
	)
	assertPGMutations(t, detail,
		pgMovement{Kind: "reserve", LocationID: testWarehouse, UserID: warehouse.User.ID, Quantity: quantity, ReservedDelta: quantity},
		pgMovement{Kind: "release", LocationID: testWarehouse, UserID: warehouse.User.ID, Quantity: quantity, ReservedDelta: -quantity},
	)
	assertPGResponse(t, f.request(http.MethodPost, testTransferPath(transfer.ID)+"/ship", warehouse.Token, ""), http.StatusConflict, nil)

	replacement := f.create(t, bandung, initialPhysical-initialReserved)
	f.action(t, warehouse.Token, replacement.ID, "approve", "approved")
	f.assertStock(t, testWarehouse, initialPhysical, initialPhysical)
}

func TestPostgresBranchAccessIsRestricted(t *testing.T) {
	f := newPGFixture(t)
	warehouse := f.login(t, "gudang@demo.local")
	jakarta := f.login(t, "jakarta@demo.local")
	bandung := f.login(t, "bandung@demo.local")
	transfer := f.create(t, jakarta, 1)
	other := f.create(t, bandung, 1)
	if transfer.DestinationID != testJakarta || other.DestinationID != testBandung {
		t.Fatalf("created transfers have unexpected destinations: %+v, %+v", transfer, other)
	}

	assertPGResponse(t, f.request(http.MethodGet, "/api/transfers", "", ""), http.StatusUnauthorized, nil)
	assertPGResponse(t, f.request(http.MethodGet, testTransferPath(transfer.ID), bandung.Token, ""), http.StatusNotFound, nil)
	assertPGResponse(t, f.request(http.MethodPost, testTransferPath(transfer.ID)+"/approve", jakarta.Token, ""), http.StatusForbidden, nil)
	assertPGResponse(t, f.request(http.MethodPost, testTransferPath(transfer.ID)+"/cancel", bandung.Token, ""), http.StatusNotFound, nil)
	assertPGResponse(t, f.request(http.MethodPost, "/api/transfers", warehouse.Token, `{"items":[{"product_id":1,"quantity":1}]}`), http.StatusForbidden, nil)

	var scoped struct{ Transfers []pgTransfer }
	assertPGResponse(t, f.request(http.MethodGet, "/api/transfers", bandung.Token, ""), http.StatusOK, &scoped)
	var foundOwn bool
	for _, row := range scoped.Transfers {
		if row.DestinationID != testBandung || row.ID == transfer.ID {
			t.Errorf("Bandung list leaked another branch's transfer: %+v", row)
		}
		if row.ID == other.ID {
			foundOwn = true
		}
	}
	if !foundOwn {
		t.Error("Bandung list omitted its own transfer")
	}
	cancelled := f.action(t, bandung.Token, other.ID, "cancel", "cancelled")
	assertPGMutations(t, cancelled)

	var stock struct {
		Locations []struct{ ID int64 }
		Stock     []struct {
			LocationID int64 `json:"location_id"`
		}
	}
	assertPGResponse(t, f.request(http.MethodGet, "/api/stock", bandung.Token, ""), http.StatusOK, &stock)
	if len(stock.Locations) != 1 || stock.Locations[0].ID != testBandung || len(stock.Stock) == 0 {
		t.Fatalf("unexpected Bandung location list or empty stock response: %+v", stock)
	}
	for _, row := range stock.Stock {
		if row.LocationID != testBandung {
			t.Errorf("Bandung stock leaked another location: %+v", row)
		}
	}

	f.action(t, warehouse.Token, transfer.ID, "approve", "approved")
	f.action(t, warehouse.Token, transfer.ID, "ship", "shipped")
	assertPGResponse(t, f.request(http.MethodPost, testTransferPath(transfer.ID)+"/receive", bandung.Token, ""), http.StatusNotFound, nil)
	assertPGResponse(t, f.request(http.MethodPost, testTransferPath(transfer.ID)+"/receive", warehouse.Token, ""), http.StatusForbidden, nil)
	assertPGResponse(t, f.request(http.MethodPost, testTransferPath(transfer.ID)+"/cancel", warehouse.Token, ""), http.StatusConflict, nil)
	assertPGStatus(t, f.detail(t, jakarta.Token, transfer.ID), transfer.ID, "shipped")
	f.action(t, jakarta.Token, transfer.ID, "receive", "received")
}
