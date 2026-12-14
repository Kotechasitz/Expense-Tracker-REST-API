package main

import (
	"database/sql"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver (pure Go, no CGO)
)

type Transaction struct {
	ID        int64  `json:"id"`
	Type      string `json:"type"`
	Amount    Satang `json:"amount"`
	Category  string `json:"category"`
	Note      string `json:"note"`
	Date      string `json:"date"`
	CreatedAt string `json:"created_at"`
}

type CategoryTotal struct {
	Type     string `json:"type"`
	Category string `json:"category"`
	Total    Satang `json:"total"`
}

type Summary struct {
	Month        string          `json:"month"`
	TotalIncome  Satang          `json:"total_income"`
	TotalExpense Satang          `json:"total_expense"`
	Balance      Satang          `json:"balance"`
	ByCategory   []CategoryTotal `json:"by_category"`
}

const schema = `
CREATE TABLE IF NOT EXISTS transactions (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	type       TEXT    NOT NULL CHECK (type IN ('income', 'expense')),
	amount     INTEGER NOT NULL CHECK (amount > 0),
	category   TEXT    NOT NULL,
	note       TEXT    NOT NULL DEFAULT '',
	date       TEXT    NOT NULL,
	created_at TEXT    NOT NULL
)`

func openDB(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// SQLite allows one writer at a time; one connection avoids "database is locked" errors.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

const selectColumns = `SELECT id, type, amount, category, note, date, created_at FROM transactions`

func scanTransaction(row interface{ Scan(...any) error }) (Transaction, error) {
	var t Transaction
	err := row.Scan(&t.ID, &t.Type, &t.Amount, &t.Category, &t.Note, &t.Date, &t.CreatedAt)
	return t, err
}

func createTransaction(db *sql.DB, t Transaction) (Transaction, error) {
	t.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	res, err := db.Exec(
		`INSERT INTO transactions (type, amount, category, note, date, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		t.Type, t.Amount, t.Category, t.Note, t.Date, t.CreatedAt)
	if err != nil {
		return Transaction{}, err
	}
	t.ID, err = res.LastInsertId()
	return t, err
}

// getTransaction returns sql.ErrNoRows when the id does not exist.
func getTransaction(db *sql.DB, id int64) (Transaction, error) {
	return scanTransaction(db.QueryRow(selectColumns+` WHERE id = ?`, id))
}

// listTransactions filters by month (YYYY-MM) and type when they are not empty.
func listTransactions(db *sql.DB, month, txType string) ([]Transaction, error) {
	query := selectColumns + ` WHERE 1 = 1`
	var args []any
	if month != "" {
		query += ` AND substr(date, 1, 7) = ?`
		args = append(args, month)
	}
	if txType != "" {
		query += ` AND type = ?`
		args = append(args, txType)
	}
	query += ` ORDER BY date DESC, id DESC`

	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Transaction{} // not nil, so an empty result encodes as [] instead of null
	for rows.Next() {
		t, err := scanTransaction(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	return list, rows.Err()
}

// updateTransaction replaces every editable field and keeps id and created_at.
// It returns sql.ErrNoRows when the id does not exist.
func updateTransaction(db *sql.DB, id int64, t Transaction) (Transaction, error) {
	res, err := db.Exec(
		`UPDATE transactions SET type = ?, amount = ?, category = ?, note = ?, date = ? WHERE id = ?`,
		t.Type, t.Amount, t.Category, t.Note, t.Date, id)
	if err != nil {
		return Transaction{}, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return Transaction{}, err
	} else if n == 0 {
		return Transaction{}, sql.ErrNoRows
	}
	return getTransaction(db, id)
}

// deleteTransaction returns sql.ErrNoRows when the id does not exist.
func deleteTransaction(db *sql.DB, id int64) error {
	res, err := db.Exec(`DELETE FROM transactions WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func monthlySummary(db *sql.DB, month string) (Summary, error) {
	rows, err := db.Query(`
		SELECT type, category, SUM(amount)
		FROM transactions
		WHERE substr(date, 1, 7) = ?
		GROUP BY type, category
		ORDER BY type, category`, month)
	if err != nil {
		return Summary{}, err
	}
	defer rows.Close()

	s := Summary{Month: month, ByCategory: []CategoryTotal{}}
	for rows.Next() {
		var c CategoryTotal
		if err := rows.Scan(&c.Type, &c.Category, &c.Total); err != nil {
			return Summary{}, err
		}
		if c.Type == "income" {
			s.TotalIncome += c.Total
		} else {
			s.TotalExpense += c.Total
		}
		s.ByCategory = append(s.ByCategory, c)
	}
	s.Balance = s.TotalIncome - s.TotalExpense
	return s, rows.Err()
}
