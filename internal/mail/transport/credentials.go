package transport

import (
	"errors"
	"strings"

	"github.com/emersion/go-sasl"
)

// Credentials 由调用方提供凭据；OAuth 访问令牌已由账户服务取得。
type Credentials struct {
	Username    string
	Password    string
	AccessToken string
}

func (c Credentials) XOAUTH2() sasl.Client { return &xoauth2{c.Username, c.AccessToken} }

type xoauth2 struct{ username, token string }

func (c *xoauth2) Start() (string, []byte, error) {
	if c.username == "" || c.token == "" || strings.ContainsAny(c.username+c.token, "\x00\x01\r\n") {
		return "", nil, errors.New("XOAUTH2 凭据无效")
	}
	return "XOAUTH2", []byte("user=" + c.username + "\x01auth=Bearer " + c.token + "\x01\x01"), nil
}

func (c *xoauth2) Next(_ []byte) ([]byte, error) { return []byte{}, nil }
