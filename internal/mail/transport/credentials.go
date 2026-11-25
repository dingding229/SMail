package transport

import "github.com/emersion/go-sasl"

// Credentials 由调用方提供凭据；访问令牌的获取与刷新留给 OAuth 任务。
type Credentials struct {
	Username    string
	Password    string
	AccessToken string
}

func (c Credentials) XOAUTH2() sasl.Client { return &xoauth2{c.Username, c.AccessToken} }

type xoauth2 struct{ username, token string }

func (c *xoauth2) Start() (string, []byte, error) {
	return "XOAUTH2", []byte("user=" + c.username + "\x01auth=Bearer " + c.token + "\x01\x01"), nil
}

func (c *xoauth2) Next(_ []byte) ([]byte, error) { return []byte{}, nil }
