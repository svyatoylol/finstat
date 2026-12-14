package cli

import (
	"bytes"
	"context"
	"fin-stat/transaction"
	"strings"
	"testing"
)

func TestParseCommand(t *testing.T) {
	cmd := ParseCommand("Add_Incoming 100 salary")
	if cmd.Name != "Add_Incoming" {
		t.Fatalf("expected Add_Incoming, got %s", cmd.Name)
	}
	if len(cmd.Args) != 2 || cmd.Args[0] != "100" || cmd.Args[1] != "salary" {
		t.Fatalf("unexpected args: %+v", cmd.Args)
	}

	empty := ParseCommand("   ")
	if empty.Name != "" || len(empty.Args) != 0 {
		t.Fatalf("expected empty command, got %+v", empty)
	}
}

func TestExecuteCommand(t *testing.T) {
	repo := transaction.NewMemoryRepository()
	svc := transaction.NewService(repo)
	sess := NewSession(0)
	ctx := context.Background()

	// Before login
	ExecuteCommand(ctx, ParsedCommand{Name: "Check_Balance"}, svc, sess)

	// Login
	ExecuteCommand(ctx, ParsedCommand{Name: "Login", Args: []string{"42"}}, svc, sess)
	if !sess.loggedIn || sess.UserID != 42 {
		t.Fatalf("expected logged in user 42, got %+v", sess)
	}

	// Add transaction
	ExecuteCommand(ctx, ParseCommand("Add_Incoming 500 salary 2024-02-29"), svc, sess)

	// Check balance
	bal, err := svc.GetBalance(ctx, 42)
	if err != nil || bal.String() != "500.00" {
		t.Fatalf("expected balance 500, got %s (err: %v)", bal, err)
	}

	report, err := svc.GetMonthlyReport(ctx, 42, "2024-02")
	if err != nil || report.Income.String() != "500.00" {
		t.Fatalf("expected February income 500, got %+v (err: %v)", report, err)
	}

	ExecuteCommand(ctx, ParseCommand("Edit_Transaction 1 550 salary"), svc, sess)
	edited, err := svc.GetByID(ctx, 42, 1)
	if err != nil || edited.Date != "2024-02-29" || edited.Amount.String() != "550.00" {
		t.Fatalf("expected updated amount and original date, got %+v (err: %v)", edited, err)
	}
}

func TestRunStreamExit(t *testing.T) {
	repo := transaction.NewMemoryRepository()
	svc := transaction.NewService(repo)

	input := strings.NewReader("Login 1\nexit\n")
	var output bytes.Buffer

	RunStream(input, &output, svc)

	if !strings.Contains(output.String(), "Enter commands") {
		t.Fatalf("expected prompt in output, got: %s", output.String())
	}
}
