package analyticsservice

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"regexp"
)

const vitalMACSize = 16

var artifactHash = regexp.MustCompile(`^[0-9a-f]{64}$`)

// SignVitalVersion 仅供静态响应使用。标记绑定内容寻址产物及其公开路径，
// 不绑定访客或当前时间，允许缓存命中和旧文档迟到上报。
func (s *Service) SignVitalVersion(project, site, path, hash string) string {
	return s.vitalToken(project, site, vitalPath(path), hash)
}

func (s *Service) vitalToken(project, site, path, hash string) string {
	if s.pepper == "" || project == "" || site == "" || path == "" || !artifactHash.MatchString(hash) {
		return ""
	}
	mac := hmac.New(sha256.New, []byte(s.pepper))
	mac.Write([]byte("gowp/vitals/v1\x00" + project + "\x00" + site + "\x00" + path + "\x00" + hash))
	return hash + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:vitalMACSize])
}

// 旧脚本、代理剥离响应头、密钥轮换或验签失败时仍计入总体，不能形成新版本分组。
func (s *Service) vitalVersion(project, site, path, token string) string {
	const hashSize = sha256.Size * 2
	if len(token) != hashSize+1+base64.RawURLEncoding.EncodedLen(vitalMACSize) {
		return ""
	}
	hash := token[:hashSize]
	if !hmac.Equal([]byte(token), []byte(s.vitalToken(project, site, path, hash))) {
		return ""
	}
	return hash
}
