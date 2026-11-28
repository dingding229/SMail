// Package backup 管理加密的 SQLite 快照与重启恢复。
package backup

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/hkdf"
	"golang.org/x/crypto/scrypt"
)

var ErrPassphrase = errors.New("备份口令无效、错误或备份文件已损坏")
var ErrSize = errors.New("备份超过大小限制")
var ErrPending = errors.New("已有待恢复备份，请等待服务重启")
var ErrRestoreKey = errors.New("备份密钥与 SMAIL_SECRET_KEY 不一致；请先取消环境变量覆盖或使用匹配的备份")
var ErrInvalid = errors.New("备份请求或文件名无效")

const magic = "SMAILBK1"
const blockSize = 1 << 20
const headerSize = len(magic) + 16 + 32 + 8

type Recipient struct {
	Salt   [16]byte `json:"salt"`
	Public [32]byte `json:"public"`
}

func privateKey(phrase string, salt []byte) (*ecdh.PrivateKey, error) {
	if len(phrase) > 1024 || utf8.RuneCountInString(phrase) < 12 {
		return nil, ErrPassphrase
	}
	seed, err := scrypt.Key([]byte(phrase), salt, 32768, 8, 1, 32)
	if err != nil {
		return nil, err
	}
	defer clear(seed)
	return ecdh.X25519().NewPrivateKey(seed)
}
func recipient(phrase string) (r Recipient, err error) {
	if _, err = rand.Read(r.Salt[:]); err != nil {
		return r, err
	}
	key, err := privateKey(phrase, r.Salt[:])
	if err != nil {
		return r, err
	}
	copy(r.Public[:], key.PublicKey().Bytes())
	return r, nil
}

type Metadata struct {
	Version string    `json:"version"`
	Schema  int       `json:"schema"`
	Created time.Time `json:"createdAt"`
	Key     [32]byte  `json:"key"`
}

func aesKey(key *ecdh.PrivateKey, pub []byte, header []byte) (cipher.AEAD, error) {
	p, err := ecdh.X25519().NewPublicKey(pub)
	if err != nil {
		return nil, ErrPassphrase
	}
	shared, err := key.ECDH(p)
	if err != nil {
		return nil, ErrPassphrase
	}
	defer clear(shared)
	var raw [32]byte
	if _, err = io.ReadFull(hkdf.New(sha256.New, shared, header, []byte("smail/backup/aes-gcm/v1")), raw[:]); err != nil {
		return nil, err
	}
	defer clear(raw[:])
	block, err := aes.NewCipher(raw[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
func nonce(header []byte, index uint32) [12]byte {
	var out [12]byte
	copy(out[:8], header[headerSize-8:])
	binary.BigEndian.PutUint32(out[8:], index)
	return out
}
func encrypt(ctx context.Context, w io.Writer, r Recipient, meta Metadata, db io.Reader) error {
	ephemeral, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	header := make([]byte, headerSize)
	copy(header, magic)
	copy(header[8:], r.Salt[:])
	copy(header[24:], ephemeral.PublicKey().Bytes())
	if _, err = rand.Read(header[56:]); err != nil {
		return err
	}
	box, err := aesKey(ephemeral, r.Public[:], header)
	if err != nil {
		return err
	}
	if _, err = w.Write(header); err != nil {
		return err
	}
	payload, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	var size [4]byte
	binary.BigEndian.PutUint32(size[:], uint32(len(payload)))
	src := io.MultiReader(bytes.NewReader(size[:]), bytes.NewReader(payload), db)
	buf := make([]byte, blockSize)
	out := make([]byte, 0, blockSize+box.Overhead())
	for i := uint32(0); i < 1<<24; i++ {
		if err = ctx.Err(); err != nil {
			return err
		}
		n, e := io.ReadFull(src, buf)
		if e != nil && e != io.EOF && e != io.ErrUnexpectedEOF {
			return e
		}
		iv := nonce(header, i)
		sealed := box.Seal(out[:0], iv[:], buf[:n], header)
		binary.BigEndian.PutUint32(size[:], uint32(len(sealed)))
		if _, err = w.Write(size[:]); err != nil {
			return err
		}
		if _, err = w.Write(sealed); err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
	}
	return ErrSize
}

type decoder struct {
	ctx          context.Context
	src          io.Reader
	header       []byte
	box          cipher.AEAD
	index        uint32
	pending, buf []byte
	done         bool
}

func (d *decoder) Read(p []byte) (int, error) {
	if d.done {
		return 0, io.EOF
	}
	if err := d.ctx.Err(); err != nil {
		return 0, err
	}
	if len(d.pending) == 0 {
		var raw [4]byte
		if _, err := io.ReadFull(d.src, raw[:]); err != nil {
			return 0, ErrPassphrase
		}
		n := binary.BigEndian.Uint32(raw[:])
		if n < uint32(d.box.Overhead()) || n > uint32(len(d.buf)) || d.index >= 1<<24 {
			return 0, ErrPassphrase
		}
		if _, err := io.ReadFull(d.src, d.buf[:n]); err != nil {
			return 0, ErrPassphrase
		}
		iv := nonce(d.header, d.index)
		d.index++
		var err error
		d.pending, err = d.box.Open(d.buf[:0], iv[:], d.buf[:n], d.header)
		if err != nil {
			return 0, ErrPassphrase
		}
		if len(d.pending) == 0 {
			if _, err := io.ReadFull(d.src, raw[:1]); err != io.EOF {
				return 0, ErrPassphrase
			}
			d.done = true
			return 0, io.EOF
		}
	}
	n := copy(p, d.pending)
	d.pending = d.pending[n:]
	return n, nil
}
func decrypt(ctx context.Context, src io.Reader, phrase string, dst io.Writer, max int64) (Metadata, error) {
	var meta Metadata
	header := make([]byte, headerSize)
	if _, err := io.ReadFull(src, header); err != nil || string(header[:8]) != magic {
		return meta, ErrPassphrase
	}
	secret, err := privateKey(phrase, header[8:24])
	if err != nil {
		return meta, err
	}
	box, err := aesKey(secret, header[24:56], header)
	if err != nil {
		return meta, err
	}
	d := &decoder{ctx: ctx, src: src, header: header, box: box, buf: make([]byte, blockSize+box.Overhead())}
	var size [4]byte
	if _, err = io.ReadFull(d, size[:]); err != nil {
		return meta, ErrPassphrase
	}
	n := binary.BigEndian.Uint32(size[:])
	if n == 0 || n > 4096 {
		return meta, ErrPassphrase
	}
	raw := make([]byte, n)
	if _, err = io.ReadFull(d, raw); err != nil || json.Unmarshal(raw, &meta) != nil || meta.Schema < 1 || meta.Created.IsZero() {
		return meta, ErrPassphrase
	}
	count, err := io.Copy(dst, io.LimitReader(d, max+1))
	if count > max {
		return meta, ErrSize
	}
	if err != nil {
		return meta, err
	}
	if !d.done {
		return meta, ErrPassphrase
	}
	return meta, nil
}
