package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

var (
	coreClient           = &http.Client{Timeout: 5 * time.Second}
	errAlreadyCharged    = errors.New("already charged")
	errInsufficientFunds = errors.New("insufficient funds")
)

func callCore(method, path string, body, out any) (int, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(data)
	}

	req, err := http.NewRequest(method, coreURL+path, reader)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Key", internalKey)

	resp, err := coreClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK && out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return 0, err
		}
	}
	return resp.StatusCode, nil
}

func getBalance(userID string) (float64, error) {
	var out struct {
		Balance float64 `json:"balance"`
	}
	status, err := callCore(http.MethodGet, "/internal/wallets/"+url.PathEscape(userID), nil, &out)
	if err != nil {
		return 0, err
	}
	if status != http.StatusOK {
		return 0, fmt.Errorf("core-service returned %d", status)
	}
	return out.Balance, nil
}

func charge(p Payment) (float64, error) {
	var out struct {
		NewBalance float64 `json:"newBalance"`
	}
	status, err := callCore(http.MethodPost, "/internal/payments", map[string]any{
		"transactionID": p.ID,
		"userID":        p.UserID,
		"merchantID":    p.MerchantID,
		"amount":        p.Amount,
		"description":   p.Description,
	}, &out)
	if err != nil {
		return 0, err
	}

	switch status {
	case http.StatusOK:
		return out.NewBalance, nil
	case http.StatusConflict:
		return 0, errAlreadyCharged
	case http.StatusBadRequest:
		return 0, errInsufficientFunds
	}
	return 0, fmt.Errorf("core-service returned %d", status)
}
