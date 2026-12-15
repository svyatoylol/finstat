package transaction

type TransactionType string

const (
	Incoming TransactionType = "incoming"
	Outgoing TransactionType = "outgoing"
)

type Transaction struct {
	ID        int64
	UserID    int64
	Type      TransactionType
	Amount    Money
	Category  string
	Date      string // YYYY-MM-DD, or empty for a legacy transaction with an unknown date.
	AccountID *int64 // Nil uses the default account on create and preserves the account on update.
}
