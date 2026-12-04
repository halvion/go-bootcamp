package main

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"instagram/shared"
)

const feedTTL = 15 * time.Second

func following(ctx context.Context, userID string) ([]string, error) {
	key := "following:" + userID
	var out struct {
		IDs []string `json:"ids"`
	}
	if shared.GetJSON(ctx, cache, key, &out.IDs) {
		return out.IDs, nil
	}
	if err := shared.CallInternal(ctx, http.MethodGet, userURL+"/internal/users/"+userID+"/following", nil, &out); err != nil {
		return nil, err
	}
	shared.SetJSON(ctx, cache, key, out.IDs, feedTTL)
	return out.IDs, nil
}

func feedHandler(c *gin.Context) {
	me := c.GetString("userID")
	key := "feed:" + me
	firstPage := c.Query("cursor") == "" && c.Query("limit") == ""

	var p page
	if firstPage && shared.GetJSON(c, cache, key, &p) {
		c.Header("X-Cache", "hit")
		c.JSON(http.StatusOK, p)
		return
	}

	ids, err := following(c, me)
	if err != nil {
		log.Error("load following", zap.Error(err))
		shared.Fail(c, http.StatusServiceUnavailable, "could not load feed")
		return
	}

	p, err = paginate(c, db.Where("user_id IN ?", append(ids, me)))
	if err != nil {
		shared.Fail(c, http.StatusInternalServerError, "could not load feed")
		return
	}
	if firstPage {
		shared.SetJSON(c, cache, key, p, feedTTL)
	}
	c.Header("X-Cache", "miss")
	c.JSON(http.StatusOK, p)
}
