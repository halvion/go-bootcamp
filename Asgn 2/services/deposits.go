package services

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const depositsDir = "data/deposits"

const interestRate = 0.01 // 1% per minute

func depositPath(name string) string {
	return filepath.Join(depositsDir, name+".txt")
}

func AddDeposit(name, amount string) error {
	// validate the amount
	depositAmount, err := strconv.ParseFloat(amount, 64)
	if err != nil {
		return fmt.Errorf("invalid deposit amount format for account %q", name)
	}
	if depositAmount <= 0 {
		return fmt.Errorf("deposit amount for account %q must be positive", name)
	}

	// validate if the account exists
	if !accountExists(name) {
		return fmt.Errorf("account %q does not exist", name)
	}
	if err := os.MkdirAll(depositsDir, dirMode); err != nil {
		return err
	}

	// add one line: <amount>|<timestamp>
	file, err := os.OpenFile(depositPath(name), os.O_APPEND|os.O_CREATE|os.O_WRONLY, fileMode)
	if err != nil {
		return err
	}
	defer file.Close()

	if _, err := fmt.Fprintf(file, "%.2f|%s\n", depositAmount, now()); err != nil {
		return err
	}

	return logAction(name, fmt.Sprintf("added deposit %.2f", depositAmount))
}

func AccrueInterest() error {
	// validate if there are any deposits
	files, err := os.ReadDir(depositsDir)
	if err != nil {
		return fmt.Errorf("no deposits found")
	}

	for _, f := range files {
		name := strings.TrimSuffix(f.Name(), ".txt")
		if err := accrueFile(name); err != nil {
			return fmt.Errorf("failed to accrue interest for %q: %v", name, err)
		}
	}

	return nil
}

// accrueFile updates every deposit line in one user's deposit file
func accrueFile(name string) error {
	data, err := os.ReadFile(depositPath(name))
	if err != nil {
		return err
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")

	for i, line := range lines {
		// validate the line format: <amount>|<timestamp>
		parts := strings.Split(line, "|")
		if len(parts) != 2 {
			return fmt.Errorf("bad line %q", line)
		}
		amount, err := strconv.ParseFloat(parts[0], 64)
		if err != nil {
			return fmt.Errorf("bad amount in line %q", line)
		}
		lastUpdate, err := time.Parse(time.RFC3339, parts[1])
		if err != nil {
			return fmt.Errorf("bad timestamp in line %q", line)
		}

		// skip if less than 1 minute has passed
		minutes := int(time.Since(lastUpdate).Minutes())
		if minutes < 1 {
			continue
		}

		// compound 1% for every full minute
		oldAmount := amount
		for m := 0; m < minutes; m++ {
			amount = amount * (1 + interestRate)
		}

		// move the timestamp forward only by the minutes we counted
		lastUpdate = lastUpdate.Add(time.Duration(minutes) * time.Minute)
		lines[i] = fmt.Sprintf("%.2f|%s", amount, lastUpdate.Format(time.RFC3339))

		fmt.Printf("%s: %.2f -> %.2f (%d minutes)\n", name, oldAmount, amount, minutes)
		logAction(name, fmt.Sprintf("interest %.2f -> %.2f for %d minutes", oldAmount, amount, minutes))
	}

	content := strings.Join(lines, "\n") + "\n"
	return os.WriteFile(depositPath(name), []byte(content), fileMode)
}
