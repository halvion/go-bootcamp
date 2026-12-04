package services

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const accountsDir = "data/accounts"

const (
	fileMode = 0644
	dirMode  = 0755
)

func accountPath(name string) string {
	return filepath.Join(accountsDir, name+".txt")
}

func accountExists(name string) bool {
	_, err := os.Stat(accountPath(name))
	return err == nil
}

func CreateAccount(name, amount string) error {
	// validate the balance
	balance, err := strconv.ParseFloat(amount, 64)
	if err != nil {
		return fmt.Errorf("invalid balance format for account %q", name)
	}
	if balance < 0 {
		return fmt.Errorf("balance for account %q cannot be negative", name)
	}

	// validate if the account already exists
	if accountExists(name) {
		return fmt.Errorf("account %q already exists", name)
	}
	if err := os.MkdirAll(accountsDir, dirMode); err != nil {
		return err
	}

	// first line is the balance, the next lines are the transaction log
	content := fmt.Sprintf("%.2f\n%s | create account | %.2f\n", balance, now(), balance)
	if err := os.WriteFile(accountPath(name), []byte(content), fileMode); err != nil {
		return err
	}

	return logAction(name, fmt.Sprintf("created account with %.2f", balance))
}

func Transfer(from, to, amount string) error {
	// validate the amount
	transferAmount, err := strconv.ParseFloat(amount, 64)
	if err != nil {
		return fmt.Errorf("invalid transfer amount format from %q to %q", from, to)
	}
	if transferAmount <= 0 {
		return fmt.Errorf("transfer amount from %q to %q must be positive", from, to)
	}

	// validate the accounts
	if from == to {
		return fmt.Errorf("cannot transfer to the same account %q", from)
	}
	if !accountExists(from) {
		return fmt.Errorf("source account %q does not exist", from)
	}
	if !accountExists(to) {
		return fmt.Errorf("destination account %q does not exist", to)
	}

	// read the balances of both accounts
	fromBalance, err := readBalance(from)
	if err != nil {
		return fmt.Errorf("failed to read balance for account %q: %v", from, err)
	}
	toBalance, err := readBalance(to)
	if err != nil {
		return fmt.Errorf("failed to read balance for account %q: %v", to, err)
	}

	// check if the source account has enough balance
	if fromBalance < transferAmount {
		return fmt.Errorf("insufficient funds in account %q for transfer of %.2f", from, transferAmount)
	}

	// perform the transfer
	fromBalance -= transferAmount
	toBalance += transferAmount

	// write the updated balances back to the files
	fromNote := fmt.Sprintf("%s | transfer to %s | -%.2f", now(), to, transferAmount)
	toNote := fmt.Sprintf("%s | transfer from %s | +%.2f", now(), from, transferAmount)
	if err := writeBalance(from, fromBalance, fromNote); err != nil {
		return fmt.Errorf("failed to update balance for account %q: %v", from, err)
	}
	if err := writeBalance(to, toBalance, toNote); err != nil {
		return fmt.Errorf("failed to update balance for account %q: %v", to, err)
	}

	logAction(from, fmt.Sprintf("sent %.2f to %s", transferAmount, to))
	logAction(to, fmt.Sprintf("received %.2f from %s", transferAmount, from))
	return nil
}

// now returns the current time as text, used in every log line
func now() string {
	return time.Now().Format(time.RFC3339)
}

// readLines reads the account file and splits it into lines
func readLines(name string) ([]string, error) {
	data, err := os.ReadFile(accountPath(name))
	if err != nil {
		return nil, err
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n"), nil
}

func readBalance(name string) (float64, error) {
	lines, err := readLines(name)
	if err != nil {
		return 0, err
	}
	return strconv.ParseFloat(lines[0], 64)
}

// writeBalance replaces the first line (balance) and adds a note to the log
func writeBalance(name string, balance float64, note string) error {
	lines, err := readLines(name)
	if err != nil {
		return err
	}

	lines[0] = fmt.Sprintf("%.2f", balance)
	lines = append(lines, note)

	content := strings.Join(lines, "\n") + "\n"
	return os.WriteFile(accountPath(name), []byte(content), fileMode)
}
