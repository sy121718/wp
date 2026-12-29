// 命令 totp-enroll 为单个管理员在本地生成绑定与二维码，不联网、不输出密钥。
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pquerna/otp/totp"
	json "go_wp/pkg/jsonx"
)

func main() {
	id := flag.Uint64("id", 0, "管理员 ID")
	out := flag.String("out", "", "新建的私密目录")
	issuer := flag.String("issuer", "GoWP", "凭据签发者")
	flag.Parse()
	if err := enroll(*id, *out, *issuer); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("已生成 binding.json 和 qr.png。请安全分发并移除临时副本。")
}

func enroll(id uint64, out, issuer string) (err error) {
	issuer = strings.TrimSpace(issuer)
	if id == 0 || out == "" || issuer == "" || strings.Contains(issuer, ":") || len(issuer) > 80 {
		return errors.New("需要 -id 正整数、-out 新目录和有效的签发者名称")
	}
	account := strconv.FormatUint(id, 10)
	key, err := totp.Generate(totp.GenerateOpts{Issuer: issuer, AccountName: account, SecretSize: 20})
	if err != nil {
		return errors.New("无法生成动态码密钥")
	}
	img, err := key.Image(512, 512)
	if err != nil {
		return errors.New("无法生成绑定二维码")
	}
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, img); err != nil {
		return errors.New("无法编码绑定二维码")
	}
	binding, err := json.Marshal(map[string]string{account: key.Secret()})
	if err != nil {
		return errors.New("无法编码绑定配置")
	}
	if err := os.Mkdir(out, 0700); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			// 只移除本次创建的文件，不递归删除目录。
			for _, name := range []string{"binding.json", "qr.png", ""} {
				if cleanup := os.Remove(filepath.Join(out, name)); cleanup != nil && !os.IsNotExist(cleanup) {
					err = errors.Join(err, cleanup)
				}
			}
		}
	}()
	if err := os.WriteFile(filepath.Join(out, "binding.json"), binding, 0600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(out, "qr.png"), pngData.Bytes(), 0600)
}
