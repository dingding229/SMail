package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"
)

const healthTimeout = 2 * time.Second

func healthURL(listen string) (string, error) {
	if listen == "" {
		listen = ":8080"
	}
	host, port, err := net.SplitHostPort(listen)
	n, portErr := strconv.Atoi(port)
	if err != nil || portErr != nil || n < 1 || n > 65535 {
		return "", errors.New("SMAIL_LISTEN 必须是有效的主机:端口")
	}
	switch host {
	case "", "0.0.0.0":
		host = "127.0.0.1"
	default:
		if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() {
			host = "::1"
		}
	}
	return "http://" + net.JoinHostPort(host, port) + "/api/v1/health", nil
}

func healthcheck(listen string) error {
	url, err := healthURL(listen)
	if err != nil {
		return err
	}
	// 探针不读取启动密钥、不会使用环境代理，也不跟随重定向。
	client := http.Client{Timeout: healthTimeout, Transport: &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Get(url)
	if err != nil {
		return errors.New("无法连接 SMail 健康接口")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("SMail 健康接口返回 HTTP %d", response.StatusCode)
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&body); err != nil || body.Status != "ok" {
		return errors.New("SMail 健康接口未报告正常状态")
	}
	return nil
}

func checkDataDir(path string) error {
	if err := os.MkdirAll(path, 0700); err != nil {
		return dataDirError(path, err)
	}
	file, err := os.CreateTemp(path, ".smail-write-check-")
	if err != nil {
		return dataDirError(path, err)
	}
	// 实际创建并写入文件，检查只读挂载、权限或空间不足等错误。
	_, writeErr := file.WriteString("smail\n")
	if err := errors.Join(writeErr, file.Close(), os.Remove(file.Name())); err != nil {
		return dataDirError(path, err)
	}
	return nil
}

func dataDirError(path string, err error) error {
	uid := os.Geteuid()
	if uid < 0 {
		uid = 65532
	}
	return fmt.Errorf("数据目录 %q 不可写；请确认挂载为可读写，并授予 UID %d 写权限（例如在宿主机执行 chown %d <数据目录>）：%w", path, uid, uid, err)
}
