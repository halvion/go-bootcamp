package shared

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

var (
	secret      = []byte(Env("JWT_SECRET", "dev-only-secret-change-me"))
	internalKey = Env("INTERNAL_KEY", "dev-only-internal-key")
)

type Claims struct {
	UserID   string `json:"userID"`
	Username string `json:"username"`
	jwt.RegisteredClaims
}

func NewToken(userID, username string) (string, error) {
	return jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		UserID:           userID,
		Username:         username,
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour))},
	}).SignedString(secret)
}

func Auth(c *gin.Context) {
	token, found := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !found {
		token = c.Query("token")
	}

	var cl Claims
	_, err := jwt.ParseWithClaims(token, &cl,
		func(*jwt.Token) (any, error) { return secret, nil },
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		Fail(c, http.StatusUnauthorized, "unauthorized")
		return
	}

	c.Set("userID", cl.UserID)
	c.Set("username", cl.Username)
	c.Next()
}

func Internal(c *gin.Context) {
	if c.GetHeader("X-Internal-Key") != internalKey {
		Fail(c, http.StatusUnauthorized, "unauthorized")
		return
	}
	c.Next()
}

func Fail(c *gin.Context, status int, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"error": msg})
}
