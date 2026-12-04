package models

import (
	"log"

	"golang.org/x/crypto/bcrypt"
)

type User struct {
	ID       int
	Name     string
	Username string
	Password string
}

var users = make(map[string]User)

func Seed() {
	seed := []User{
		{ID: 1, Name: "User 1", Username: "user1", Password: "StrongPassword"},
		{ID: 2, Name: "User 2", Username: "user2", Password: "AnotherStrongPassword"},
	}

	for _, u := range seed {
		hash, err := bcrypt.GenerateFromPassword([]byte(u.Password), 10)
		if err != nil {
			log.Fatal(err)
		}
		u.Password = string(hash)
		users[u.Username] = u
	}
}

func FindByUsername(username string) (User, bool) {
	u, ok := users[username]
	return u, ok
}

func (u User) CheckPassword(plain string) bool {
	return bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(plain)) == nil
}
