package api

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fin-stat/migrations"
	"fin-stat/transaction"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/lib/pq"
)

func TestPostgresMigrationsAndDepositClosure(t *testing.T) {
	ctx, db := openPostgresTestSchema(t)
	exec := func(statement string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	exec(migrations.InitialMigration)
	exec(`INSERT INTO transactions (user_id, type, amount, category)
	      VALUES (7, 'incoming', 1000, 'salary'), (7, 'outgoing', 25, 'food')`)
	applyPostgresMigrations(t, ctx, db)
	applyPostgresMigrations(t, ctx, db)

	handler := NewHandler(transaction.NewService(transaction.NewPostgresRepository(db)))
	call := func(method, path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		return requireStatus(t, request(t, handler, method, path, body), status)
	}
	var history []transactionResponse
	decode(t, call("GET", "/transactions?account_id=0", "", 200), &history)
	if len(history) != 2 || history[0].Date != nil || history[1].Date != nil ||
		history[0].Amount.String() != "1000.00" || history[1].Amount.String() != "25.00" {
		t.Fatalf("legacy transactions changed: %+v", history)
	}
	var main transaction.CapitalItem
	decode(t, call("GET", "/capital/items/0", "", 200), &main)
	if main.Balance.String() != "975.00" {
		t.Fatalf("main balance after migration = %s, want 975.00", main.Balance)
	}

	var savings, deposit transaction.CapitalItem
	decode(t, call("POST", "/capital/items", `{"kind":"savings","name":"Reserve","amount":40}`, 201), &savings)
	decode(t, call("POST", "/capital/items", `{"kind":"deposit","name":"Term deposit","amount":400,
		"annual_rate":36.50,"started_on":"2020-02-28","matures_on":"2020-03-01","source_account_id":0}`, 201), &deposit)
	if deposit.Balance.String() != "400.80" {
		t.Fatalf("deposit balance = %s, want 400.80", deposit.Balance)
	}
	decode(t, call("GET", "/capital/items/0", "", 200), &main)
	if main.Balance.String() != "575.00" {
		t.Fatalf("main balance after funding = %s, want 575.00", main.Balance)
	}

	path := fmt.Sprintf("/capital/deposits/%d/close", deposit.ID)
	body := fmt.Sprintf(`{"destination_account_id":%d}`, savings.ID)
	var replies [2]*httptest.ResponseRecorder
	var workers sync.WaitGroup
	start := make(chan struct{})
	for i := range replies {
		workers.Go(func() {
			<-start
			replies[i] = request(t, handler, http.MethodPost, path, body)
		})
	}
	close(start)
	workers.Wait()
	for _, response := range replies {
		var closed transaction.CapitalItem
		decode(t, requireStatus(t, response, 200), &closed)
		if closed.Payout == nil || closed.Payout.String() != "400.80" {
			t.Fatalf("unexpected payout: %+v", closed)
		}
	}
	call("POST", path, `{"destination_account_id":0}`, 409)
	decode(t, call("GET", fmt.Sprintf("/capital/items/%d", savings.ID), "", 200), &savings)
	if savings.Balance.String() != "440.80" {
		t.Fatalf("destination balance after concurrent closures = %s, want 440.80", savings.Balance)
	}
	var capital transaction.CapitalSummary
	decode(t, call("GET", "/capital", "", 200), &capital)
	if capital.Deposits.Count != 0 || capital.Total.String() != "1015.80" {
		t.Fatalf("unexpected capital after closing deposit: %+v", capital)
	}
}

func TestPostgresAccountTransfers(t *testing.T) {
	ctx, db := openPostgresTestSchema(t)
	applyPostgresMigrations(t, ctx, db)
	testAccountTransfers(t, NewHandler(transaction.NewService(transaction.NewPostgresRepository(db))))
}

func TestPostgresTransferHistory(t *testing.T) {
	ctx, db := openPostgresTestSchema(t)
	applyPostgresMigrations(t, ctx, db)
	testTransferHistory(t, NewHandler(transaction.NewService(transaction.NewPostgresRepository(db))))
}

func TestPostgresTransferReversal(t *testing.T) {
	ctx, db := openPostgresTestSchema(t)
	applyPostgresMigrations(t, ctx, db)
	testTransferReversal(t, NewHandler(transaction.NewService(transaction.NewPostgresRepository(db))))
}

func openPostgresTestSchema(t *testing.T) (context.Context, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("FINSTAT_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("set FINSTAT_TEST_POSTGRES_URL to a disposable PostgreSQL database")
	}
	target, err := url.Parse(dsn)
	if err != nil || (target.Scheme != "postgres" && target.Scheme != "postgresql") {
		t.Fatal("FINSTAT_TEST_POSTGRES_URL must be a PostgreSQL connection URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	admin, err := sql.Open("postgres", target.String())
	if err != nil {
		t.Fatal("cannot open test database")
	}
	t.Cleanup(func() { admin.Close() })

	var nonce [12]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("finstat_test_%x", nonce)
	quoted := pq.QuoteIdentifier(schema)
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := admin.ExecContext(cleanup, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Errorf("remove test schema: %v", err)
		}
	})
	query := target.Query()
	query.Set("search_path", schema)
	target.RawQuery = query.Encode()
	db, err := sql.Open("postgres", target.String())
	if err != nil {
		t.Fatal("cannot open test schema")
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(4)
	return ctx, db
}

func applyPostgresMigrations(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	if err := migrations.Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
}
