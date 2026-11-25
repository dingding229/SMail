package imap

import (
	"mime"

	"github.com/emersion/go-message"
	"github.com/emersion/go-message/charset"
	"golang.org/x/text/encoding/traditionalchinese"
)

func init() {
	// 部分旧邮件使用未列入标准别名表的 Big5 标签。
	charset.RegisterEncoding("big5_tw", traditionalchinese.Big5)
}

func WordDecoder() *mime.WordDecoder { return &mime.WordDecoder{CharsetReader: message.CharsetReader} }
