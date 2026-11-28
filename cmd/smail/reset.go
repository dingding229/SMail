package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"smail/internal/auth"
	"smail/internal/config"
	"smail/internal/crypto"
	"smail/internal/store/factory"
)

func resetPassword(args []string) error {
	fs := flag.NewFlagSet("reset-password", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	username := fs.String("username", "", "")
	stdin := fs.Bool("password-stdin", false, "")
	if fs.Parse(args) != nil || fs.NArg() != 0 || *username == "" {
		return errors.New("用法：smail reset-password --username <用户名> [--password-stdin]")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if err = checkExistingDB(cfg.DBDSN); err != nil {
		return err
	}
	if _, err = cfg.ResolveSecret(); err != nil {
		return err
	}
	read := func() (string, error) {
		b, e := bufio.NewReaderSize(os.Stdin, 1026).ReadSlice('\n')
		if len(b) > 1025 || e != nil && e != io.EOF {
			return "", errors.New("无法读取新密码")
		}
		return strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r"), nil
	}
	var password string
	if *stdin {
		password, err = read()
	} else {
		password, err = readHidden(read)
	}
	if err != nil {
		return err
	}
	ctx := context.Background()
	repo, _, err := factory.Open(ctx, cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		return errors.New("无法打开实例数据库")
	}
	defer repo.Close()
	cipher, err := crypto.New(cfg.SecretKey)
	if err != nil {
		return err
	}
	if err = auth.New(repo, cipher, cfg.SecretKey, cfg.SessionTTL).ResetLocal(ctx, *username, password); err != nil {
		return err
	}
	fmt.Println("密码已重置，全部会话已注销；原二步验证保持不变。")
	return nil
}
func checkExistingDB(path string) error {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() {
		return errors.New("未找到已初始化实例的数据库")
	}
	return nil
}
