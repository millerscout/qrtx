// Package ledger keeps a plain-text journal of account entries.
package ledger

import (
	"errors"
	"io"
)

var errTODO = errors.New("not implemented")

// Entry is one journal line. Amount is in cents.
type Entry struct {
	Date    string
	Account string
	Amount  int64
	Memo    string
}

// Parse reads a journal.
func Parse(r io.Reader) ([]Entry, error) { return nil, errTODO }

// Format prints cents as a decimal amount.
func Format(cents int64) string { return "" }

// Balances sums amounts per account.
func Balances(entries []Entry) map[string]int64 { return nil }

// Rollup adds every account into its ancestors.
func Rollup(balances map[string]int64) map[string]int64 { return nil }

// Store is a journal file.
type Store struct{}

// Open reads the journal at path.
func Open(path string) (*Store, error) { return nil, errTODO }

// Append adds one entry and saves the journal.
func (s *Store) Append(e Entry) error { return errTODO }

// Entries returns the stored entries.
func (s *Store) Entries() []Entry { return nil }

// Run executes one command and returns its exit code.
func Run(args []string, stdout, stderr io.Writer) int { return 2 }
