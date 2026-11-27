// Package mailview 处理邮件正文展示、签名媒体和附件缓存。
package mailview

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"net/url"
	"strconv"
	"time"

	"golang.org/x/crypto/hkdf"
)

const Lifetime = 24 * time.Hour
const ProxyPath = "/api/v1/proxy/image"

type Signer struct {
	key    [32]byte
	expiry time.Time
}

func NewSigner(root [32]byte) *Signer {
	out := &Signer{}
	// 固定长度输出远小于 HKDF-SHA256 的输出上限，不会读失败。
	if _, err := io.ReadFull(hkdf.New(sha256.New, root[:], nil, []byte("smail/media-url/v1")), out.key[:]); err != nil {
		panic(err)
	}
	return out
}

func (s *Signer) mac(path string, params url.Values, expires string) []byte {
	h := hmac.New(sha256.New, s.key[:])
	io.WriteString(h, "GET\n"+path+"\n"+params.Encode()+"\n"+expires)
	return h.Sum(nil)
}

// Until 派生只用于签名的作用域，不改全局签名器；媒体链接不能长于只读票据。
func (s *Signer) Until(expiry time.Time) *Signer { copy := *s; copy.expiry = expiry; return &copy }

func (s *Signer) sign(path string, params url.Values, now time.Time) string {
	until := now.Add(Lifetime)
	if !s.expiry.IsZero() && s.expiry.Before(until) {
		until = s.expiry
	}
	expires := strconv.FormatInt(until.Unix(), 10)
	mac := s.mac(path, params, expires)
	params.Set("exp", expires)
	params.Set("sig", base64.RawURLEncoding.EncodeToString(mac))
	return path + "?" + params.Encode()
}

func AttachmentPath(messageID, attachmentID string) string {
	return "/api/v1/messages/" + url.PathEscape(messageID) + "/attachments/" + url.PathEscape(attachmentID)
}

func (s *Signer) Attachment(messageID, attachmentID string, now time.Time) string {
	return s.AttachmentURL(messageID, attachmentID, true, now)
}

func (s *Signer) AttachmentURL(id, part string, inline bool, now time.Time) string {
	return s.sign(AttachmentPath(id, part), url.Values{"inline": {strconv.FormatBool(inline)}}, now)
}

func (s *Signer) Proxy(target string, now time.Time) string {
	return s.sign(ProxyPath, url.Values{"url": {target}}, now)
}

// Verify 校验路径及唯一的业务参数，不接受重复或未签名的参数。
func (s *Signer) Verify(path string, query url.Values, key string, now time.Time) bool {
	if len(query) != 3 || len(query[key]) != 1 || len(query["sig"]) != 1 || len(query["exp"]) != 1 {
		return false
	}
	value, exp := query.Get(key), query.Get("exp")
	if value == "" || len(exp) > 19 || len(query.Get("sig")) != 43 {
		return false
	}
	until, err := strconv.ParseInt(exp, 10, 64)
	if err != nil || until <= now.Unix() || until > now.Add(Lifetime).Unix() || strconv.FormatInt(until, 10) != exp {
		return false
	}
	mac, err := base64.RawURLEncoding.Strict().DecodeString(query.Get("sig"))
	return err == nil && hmac.Equal(mac, s.mac(path, url.Values{key: {value}}, exp))
}
