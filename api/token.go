package api

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// defaultTokenTTL 是会话 token 的默认有效期。
const defaultTokenTTL = 30 * 24 * time.Hour

// ErrInvalidToken 表示会话 token 格式不对、签名不匹配或已过期。
var ErrInvalidToken = errors.New("会话 token 无效")

// tokenPayload 是 token 里携带的信息：只包含账号 ID 和过期时间，不包含密码等敏感数据。
type tokenPayload struct {
	AccountID uint  `json:"sub"`
	ExpiresAt int64 `json:"exp"`
}

// tokenSigner 签发和校验无状态的客户端会话 token（HMAC-SHA256）。
// 不写数据库：服务端只要用同一份密钥验证签名，就知道 token 属于哪个账号。
// 因此服务端仍然保留原来的多账号数据库，不需要新增表。
type tokenSigner struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

func newTokenSigner(secret []byte, ttl time.Duration) *tokenSigner {
	if ttl <= 0 {
		ttl = defaultTokenTTL
	}
	if len(secret) == 0 {
		secret = randomSecret()
	}
	return &tokenSigner{secret: secret, ttl: ttl, now: time.Now}
}

// randomSecret 生成 32 字节随机会话密钥。
func randomSecret() []byte {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		panic("无法生成随机会话密钥: " + err.Error())
	}
	return buf
}

// Issue 为账号签发一个会话 token，同时返回过期时间。
func (s *tokenSigner) Issue(accountID uint) (string, time.Time, error) {
	expiresAt := s.now().Add(s.ttl)
	raw, err := json.Marshal(tokenPayload{AccountID: accountID, ExpiresAt: expiresAt.Unix()})
	if err != nil {
		return "", time.Time{}, err
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	signature := s.sign(encoded)
	return encoded + "." + base64.RawURLEncoding.EncodeToString(signature), expiresAt, nil
}

func (s *tokenSigner) sign(encoded string) []byte {
	mac := hmac.New(sha256.New, s.secret)
	_, _ = mac.Write([]byte(encoded))
	return mac.Sum(nil)
}

// Verify 校验 token 并返回其中的账号 ID。
func (s *tokenSigner) Verify(token string) (uint, error) {
	encoded, sigPart, ok := strings.Cut(token, ".")
	if !ok || encoded == "" || sigPart == "" {
		return 0, ErrInvalidToken
	}
	signature, err := base64.RawURLEncoding.DecodeString(sigPart)
	if err != nil {
		return 0, ErrInvalidToken
	}
	if !hmac.Equal(signature, s.sign(encoded)) {
		return 0, ErrInvalidToken
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return 0, ErrInvalidToken
	}
	var payload tokenPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return 0, ErrInvalidToken
	}
	if payload.AccountID == 0 || s.now().Unix() >= payload.ExpiresAt {
		return 0, ErrInvalidToken
	}
	return payload.AccountID, nil
}
