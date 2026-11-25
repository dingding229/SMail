// Package crypto 为持久化凭据提供带版本的认证加密。
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
)

const formatV1 byte = 1

var ErrCiphertext = errors.New("密文无效或版本不支持")

type Cipher struct{ aead cipher.AEAD }

func New(key [32]byte) (*Cipher, error) {
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Cipher{aead: aead}, nil
}

// Seal 按版本字节、随机 nonce、密文和认证标签的顺序存储。purpose 应绑定字段或账户。
func (c *Cipher) Seal(plain []byte, purpose string) ([]byte, error) {
	size := c.aead.NonceSize()
	out := make([]byte, 1+size)
	out[0] = formatV1
	if _, err := rand.Read(out[1:]); err != nil {
		return nil, err
	}
	return c.aead.Seal(out, out[1:], plain, associatedData(purpose)), nil
}

func (c *Cipher) Open(raw []byte, purpose string) ([]byte, error) {
	size := c.aead.NonceSize()
	if len(raw) < 1+size+c.aead.Overhead() || raw[0] != formatV1 {
		return nil, ErrCiphertext
	}
	out, err := c.aead.Open(nil, raw[1:1+size], raw[1+size:], associatedData(purpose))
	if err != nil {
		return nil, ErrCiphertext
	}
	return out, nil
}

func associatedData(purpose string) []byte { return append([]byte{formatV1}, purpose...) }
