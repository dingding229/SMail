package config

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"smail/internal/localfile"
)

const SecretFilename = "secret.key"

// ResolveSecret 在应用待恢复数据后调用，避免给恢复中的数据库生成新密钥。
func (c *Config) ResolveSecret() (string, error) {
	path := filepath.Join(c.DataDir, SecretFilename)
	for range 2 {
		raw, err := localfile.Read(path, 256)
		if err == nil {
			key, e := DecodeKey(strings.TrimSpace(string(raw)))
			if e != nil {
				return "", errors.New("secret.key 格式无效，请从备份恢复原密钥")
			}
			if c.SecretFromEnv && subtle.ConstantTimeCompare(key[:], c.SecretKey[:]) != 1 {
				return "", errors.New("SMAIL_SECRET_KEY 与数据目录的 secret.key 不一致，已拒绝启动，请使用原密钥")
			}
			c.SecretKey = key
			if c.SecretFromEnv {
				return "环境变量（已与数据目录核对）", nil
			}
			return "数据目录", nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", errors.New("无法读取 secret.key，请检查数据目录及文件权限（0600）")
		}
		if !c.SecretFromEnv {
			if info, e := os.Stat(c.DBDSN); e == nil && info.Size() > 0 {
				return "", errors.New("已有数据库但缺少 secret.key；请提供原 SMAIL_SECRET_KEY 或恢复备份")
			}
			if _, err = rand.Read(c.SecretKey[:]); err != nil {
				return "", errors.New("无法生成实例密钥")
			}
		}
		data := []byte(hex.EncodeToString(c.SecretKey[:]) + "\n")
		err = localfile.Publish(path, bytes.NewReader(data), true)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", errors.New("无法在数据目录原子保存 secret.key")
		}
		if c.SecretFromEnv {
			return "环境变量（已保存至数据目录）", nil
		}
		return "首次自动生成", nil
	}
	return "", errors.New("无法确定实例密钥，请检查数据目录")
}
