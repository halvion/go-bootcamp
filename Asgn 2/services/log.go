package services

import (
	"fmt"
	"os"
	"path/filepath"
)

const historyDir = "data/history"

// logAction adds one line to data/history/<name>.txt
func logAction(name, action string) error {
	if err := os.MkdirAll(historyDir, dirMode); err != nil {
		return err
	}

	path := filepath.Join(historyDir, name+".txt")
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, fileMode)
	if err != nil {
		return err
	}
	defer file.Close()

	_, err = fmt.Fprintf(file, "%s | %s\n", now(), action)
	return err
}
