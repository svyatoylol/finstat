package cli

import (
	"context"
	"fin-stat/transaction"
	"fmt"
	"strconv"
)

func handleAddTransaction(ctx context.Context, args []string, txType transaction.TransactionType, svc *transaction.Service, sess *Session) {
	if len(args) < 2 || len(args) > 3 {
		fmt.Println("usage: Add_Incoming|Add_Outgoing <amount> <category> [YYYY-MM-DD]")
		return
	}

	amount, err := transaction.ParseAmount(args[0])
	if err != nil {
		printError(err)
		return
	}

	input := transaction.Transaction{
		UserID:   sess.UserID,
		Type:     txType,
		Amount:   amount,
		Category: args[1],
	}
	if len(args) == 3 {
		input.Date = args[2]
	}
	saved, err := svc.AddTransaction(ctx, input)
	if err != nil {
		printError(err)
		return
	}

	fmt.Printf("Added transaction #%d\n", saved.ID)
}

func handleDeleteTransaction(ctx context.Context, args []string, svc *transaction.Service, sess *Session) {
	if len(args) < 1 {
		fmt.Println("usage: Delete_Transaction <id>")
		return
	}

	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil {
		fmt.Println("invalid id:", args[0])
		return
	}

	if err := svc.DeleteTransaction(ctx, sess.UserID, id); err != nil {
		printError(err)
		return
	}

	fmt.Printf("Deleted transaction #%d\n", id)
}

func handleEditTransaction(ctx context.Context, args []string, svc *transaction.Service, sess *Session) {
	if len(args) < 3 || len(args) > 4 {
		fmt.Println("usage: Edit_Transaction <id> <amount> <category> [YYYY-MM-DD]")
		return
	}

	id, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil {
		fmt.Println("invalid id:", args[0])
		return
	}

	amount, err := transaction.ParseAmount(args[1])
	if err != nil {
		printError(err)
		return
	}

	existing, err := svc.GetByID(ctx, sess.UserID, id)
	if err != nil {
		printError(err)
		return
	}

	existing.Amount = amount
	existing.Category = args[2]
	existing.Date = ""
	existing.AccountID = nil
	if len(args) == 4 {
		existing.Date = args[3]
	}

	updated, err := svc.UpdateTransaction(ctx, sess.UserID, existing)
	if err != nil {
		printError(err)
		return
	}

	fmt.Printf("Updated transaction #%d\n", updated.ID)
}
