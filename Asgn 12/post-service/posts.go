package main

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"instagram/shared"
)

var tagRe = regexp.MustCompile(`#([\p{L}0-9_]+)`)

type postJSON struct {
	ID           string    `json:"id"`
	UserID       string    `json:"userID"`
	Username     string    `json:"username"`
	Caption      string    `json:"caption"`
	Tags         []string  `json:"tags"`
	ImageURL     string    `json:"imageURL"`
	ThumbURL     string    `json:"thumbURL"`
	LikeCount    int       `json:"likeCount"`
	CommentCount int       `json:"commentCount"`
	CreatedAt    time.Time `json:"createdAt"`
}

type page struct {
	Posts      []postJSON `json:"posts"`
	NextCursor string     `json:"nextCursor,omitempty"`
}

func parseTags(caption string) []string {
	tags := []string{}
	seen := map[string]bool{}
	for _, m := range tagRe.FindAllStringSubmatch(caption, 30) {
		t := strings.ToLower(m[1])
		if !seen[t] {
			seen[t] = true
			tags = append(tags, t)
		}
	}
	return tags
}

func toJSON(p Post) postJSON {
	return postJSON{
		ID:           p.ID,
		UserID:       p.UserID,
		Username:     p.Username,
		Caption:      p.Caption,
		Tags:         parseTags(p.Caption),
		ImageURL:     "/images/" + p.Image,
		ThumbURL:     "/images/" + p.Thumb,
		LikeCount:    p.LikeCount,
		CommentCount: p.CommentCount,
		CreatedAt:    p.CreatedAt,
	}
}

func paginate(c *gin.Context, q *gorm.DB) (page, error) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	limit = min(max(limit, 1), 50)
	if n, err := strconv.ParseInt(c.Query("cursor"), 10, 64); err == nil {
		q = q.Where("created_at < ?", time.Unix(0, n).UTC())
	}

	var posts []Post
	if err := q.Order("created_at DESC").Limit(limit).Find(&posts).Error; err != nil {
		return page{}, err
	}

	p := page{Posts: []postJSON{}}
	for _, post := range posts {
		p.Posts = append(p.Posts, toJSON(post))
	}
	if len(posts) == limit {
		p.NextCursor = strconv.FormatInt(posts[len(posts)-1].CreatedAt.UnixNano(), 10)
	}
	return p, nil
}

func sendPage(c *gin.Context, q *gorm.DB) {
	p, err := paginate(c, q)
	if err != nil {
		shared.Fail(c, http.StatusInternalServerError, "could not load posts")
		return
	}
	c.JSON(http.StatusOK, p)
}

func findPost(c *gin.Context) (Post, bool) {
	var p Post
	if err := db.First(&p, "id = ?", c.Param("id")).Error; err != nil {
		shared.Fail(c, http.StatusNotFound, "post not found")
		return p, false
	}
	return p, true
}

func createPostHandler(c *gin.Context) {
	fh, err := c.FormFile("image")
	if err != nil {
		shared.Fail(c, http.StatusBadRequest, "image file is required")
		return
	}
	caption := c.PostForm("caption")
	if len(caption) > 2200 {
		shared.Fail(c, http.StatusBadRequest, "caption must be at most 2200 chars")
		return
	}

	id := uuid.NewString()
	image, thumb, err := saveImages(fh, id)
	if errors.Is(err, errBadImage) {
		shared.Fail(c, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		log.Error("save image", zap.Error(err))
		shared.Fail(c, http.StatusInternalServerError, "could not save image")
		return
	}

	post := Post{ID: id, UserID: c.GetString("userID"), Username: c.GetString("username"), Caption: caption, Image: image, Thumb: thumb}
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&post).Error; err != nil {
			return err
		}
		for _, t := range parseTags(caption) {
			if err := tx.Create(&PostTag{PostID: id, Tag: t}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		removeImages(post)
		shared.Fail(c, http.StatusInternalServerError, "could not create post")
		return
	}

	cache.Del(c, "feed:"+post.UserID)
	c.JSON(http.StatusCreated, toJSON(post))
}

func getPostHandler(c *gin.Context) {
	if p, ok := findPost(c); ok {
		c.JSON(http.StatusOK, toJSON(p))
	}
}

func deletePostHandler(c *gin.Context) {
	p, ok := findPost(c)
	if !ok {
		return
	}
	if p.UserID != c.GetString("userID") {
		shared.Fail(c, http.StatusForbidden, "not your post")
		return
	}

	err := db.Transaction(func(tx *gorm.DB) error {
		for _, m := range []any{&PostTag{}, &Like{}, &Comment{}} {
			if err := tx.Where("post_id = ?", p.ID).Delete(m).Error; err != nil {
				return err
			}
		}
		return tx.Delete(&p).Error
	})
	if err != nil {
		shared.Fail(c, http.StatusInternalServerError, "could not delete post")
		return
	}

	removeImages(p)
	cache.Del(c, "feed:"+p.UserID)
	c.JSON(http.StatusOK, gin.H{"message": "deleted"})
}

func userPostsHandler(c *gin.Context) {
	userID := c.DefaultQuery("userID", c.GetString("userID"))
	sendPage(c, db.Where("user_id = ?", userID))
}

func tagPostsHandler(c *gin.Context) {
	tag := strings.ToLower(strings.TrimPrefix(c.Param("tag"), "#"))
	sendPage(c, db.Where("id IN (?)", db.Model(&PostTag{}).Select("post_id").Where("tag = ?", tag)))
}
