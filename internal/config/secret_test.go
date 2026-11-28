package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAutoSecretPersistsAndRejectsMismatch(t *testing.T) {
	dir := t.TempDir()
	loadAt := func(explicit string) Config {
		cfg, err := load(func(k string) string {
			switch k {
			case "SMAIL_DATA_DIR":
				return dir
			case "SMAIL_SECRET_KEY":
				return explicit
			}
			return ""
		})
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	first := loadAt("")
	src, err := first.ResolveSecret()
	if err != nil || src != "首次自动生成" || first.SecretKey == ([32]byte{}) {
		t.Fatal("未自动初始化密钥")
	}
	st, err := os.Stat(filepath.Join(dir, SecretFilename))
	if err != nil || st.Mode().Perm() != 0600 {
		t.Fatal("自动密钥文件权限错误")
	}
	second := loadAt("")
	if _, err = second.ResolveSecret(); err != nil || second.SecretKey != first.SecretKey {
		t.Fatal("重启未复用同一密钥")
	}
	wrong := loadAt(strings.Repeat("ab", 32))
	if _, err = wrong.ResolveSecret(); err == nil || !strings.Contains(err.Error(), "不一致") {
		t.Fatal("未拒绝不一致的环境密钥")
	}
	after := loadAt("")
	if _, err = after.ResolveSecret(); err != nil || after.SecretKey != first.SecretKey {
		t.Fatal("拒绝启动时改写了原密钥")
	}
}
