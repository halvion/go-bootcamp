package shared

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"go.uber.org/zap"
)

var httpClient = &http.Client{Timeout: 3 * time.Second}

type Notification struct {
	UserID    string `json:"userID"`
	Type      string `json:"type"`
	ActorID   string `json:"actorID"`
	ActorName string `json:"actorName"`
	PostID    string `json:"postID,omitempty"`
}

func CallInternal(ctx context.Context, method, url string, body, out any) error {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, url, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Key", internalKey)

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("%s %s: status %d", method, url, resp.StatusCode)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

func Notify(log *zap.Logger, n Notification) {
	if n.UserID == n.ActorID {
		return
	}
	url := Env("NOTIFICATION_SERVICE_URL", "http://localhost:8083") + "/internal/notifications"
	go func() {
		if err := CallInternal(context.Background(), http.MethodPost, url, n, nil); err != nil {
			log.Warn("notify failed", zap.String("type", n.Type), zap.Error(err))
		}
	}()
}
