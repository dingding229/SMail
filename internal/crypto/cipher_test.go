package crypto

import (
	"bytes"
	"errors"
	"testing"
)

func TestCipherRoundTripAndTamper(t *testing.T) {
	c, err := New([32]byte{1, 2, 3})
	if err != nil {
		t.Fatal(err)
	}
	plain := []byte("测试凭据")
	first, err := c.Seal(plain, "account/1")
	if err != nil {
		t.Fatal(err)
	}
	second, err := c.Seal(plain, "account/1")
	if err != nil {
		t.Fatal(err)
	}
	if first[0] != 1 || bytes.Equal(first[1:13], second[1:13]) || bytes.Contains(first, plain) {
		t.Fatal("密文版本、随机 nonce 或明文隔离不正确")
	}
	if got, err := c.Open(first, "account/1"); err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("解密失败：%v", err)
	}
	for _, i := range []int{0, 1, 13, len(first) - 1} {
		tampered := bytes.Clone(first)
		tampered[i] ^= 0x80
		if _, err := c.Open(tampered, "account/1"); !errors.Is(err, ErrCiphertext) {
			t.Errorf("应拒绝第 %d 字节被篡改的密文：%v", i, err)
		}
	}
	if _, err := c.Open(first[:8], "account/1"); !errors.Is(err, ErrCiphertext) {
		t.Errorf("未拒绝截断密文：%v", err)
	}
	if _, err := c.Open(first, "account/2"); !errors.Is(err, ErrCiphertext) {
		t.Errorf("未拒绝跨用途密文：%v", err)
	}
	other, err := New([32]byte{4})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Open(first, "account/1"); !errors.Is(err, ErrCiphertext) {
		t.Errorf("未拒绝不同密钥：%v", err)
	}
}
