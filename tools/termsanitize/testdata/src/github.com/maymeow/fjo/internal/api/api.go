package api

import "time"

type Client struct{}

func (*Client) ServerVersion() (string, error) { return "", nil }

type User struct {
	Login string
}

type Repository struct {
	FullName    string
	Description string
	Topics      []string
	Stars       int
	UpdatedAt   time.Time
	Parent      *Repository
}
