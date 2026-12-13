package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

var ErrCaptchaNotSent = errors.New("验证码发送失败")
var ErrCaptchaNotMatch = errors.New("验证码不匹配")

// PostCaptcha 模拟设备进行发送验证码
func (s *AuthService) PostCaptcha(
	ctx context.Context,
	phone string,
) error {
	publicKey, err := s.GetPublicKeyByCaptcha(ctx, s.basicUrl)
	if err != nil {
		return fmt.Errorf("获取公钥失败: %w", err)
	}
	if publicKey == "" {
		return errors.New("获取公钥失败: 公钥为空")
	}

	cryptogram, err := EncryptByMobile(publicKey, phone, "86")
	if err != nil || cryptogram == "" {
		return fmt.Errorf("加密手机号失败: %w", err)
	}

	var body bytes.Buffer

	payload := struct {
		Mode             string `json:"mode"`
		LoginAndRegister bool   `json:"loginAndRegister"`
		EncryptionKey    string `json:"encryptionKey"`
		Cryptogram       string `json:"cryptogram"`
	}{
		Mode:             "MobileCaptcha",
		LoginAndRegister: true,
		EncryptionKey:    publicKey,
		Cryptogram:       cryptogram,
	}

	if err := json.NewEncoder(&body).Encode(payload); err != nil {
		return err
	}

	reqUrl, err := url.JoinPath(s.basicUrl, "spi", "login", "checkup")
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		reqUrl,
		&body,
	)
	if err != nil {
		return err
	}

	req.Header.Set("accept", "application/json, text/plain, */*")
	req.Header.Set("content-type", "application/json")
	req.Header.Set("user-agent", "okhttp/4.12.0")

	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	// 读取响应体
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	var captchaResponse struct {
		Code    int  `json:"code"`
		Success bool `json:"success"`
	}
	if err := json.Unmarshal(respBody, &captchaResponse); err != nil {
		return err
	}

	if !captchaResponse.Success {
		return fmt.Errorf("%w: %s", ErrCaptchaNotSent, string(respBody))
	}

	return nil
}

// AuthWithCaptcha 使用手机号和验证码进行认证，返回 token 和 refreshToken
func (s *AuthService) AuthWithCaptcha(
	ctx context.Context,
	phone string,
	captcha string,
) (string, string, error) {
	var body bytes.Buffer

	payload := struct {
		Mode             string `json:"mode"`
		LoginAndRegister bool   `json:"loginAndRegister"`
		Mobile           string `json:"mobile"`
		Captcha          string `json:"captcha"`
	}{
		Mode:             "MobileCaptcha",
		LoginAndRegister: true,
		Mobile:           phone,
		Captcha:          captcha,
	}

	if err := json.NewEncoder(&body).Encode(payload); err != nil {
		return "", "", err
	}

	reqUrl, err := url.JoinPath(s.basicUrl, "spi", "login", "submit")
	if err != nil {
		return "", "", err
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		reqUrl,
		&body,
	)
	if err != nil {
		return "", "", err
	}

	req.Header.Set("accept", "application/json, text/plain, */*")
	req.Header.Set("content-type", "application/json")
	req.Header.Set("user-agent", "okhttp/4.12.0")

	resp, err := s.client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()

	// 读取响应体
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", "", err
	}

	var tokenResponse struct {
		Code int `json:"code"`

		Data struct {
			AccessToken  string `json:"accessToken"`
			RefreshToken string `json:"refreshToken"`
		} `json:"data"`

		Success bool   `json:"success"`
		Tracer  string `json:"tracer"`
		Message string `json:"message"`
		Status  int    `json:"status"`
	}

	if err := json.Unmarshal(respBody, &tokenResponse); err != nil {
		return "", "", err
	}

	if !tokenResponse.Success || tokenResponse.Data.AccessToken == "" || tokenResponse.Data.RefreshToken == "" {
		return "", "", ErrCaptchaNotMatch
	}

	return tokenResponse.Data.AccessToken, tokenResponse.Data.RefreshToken, nil
}

// GetPublicKeyByCaptcha 获取公钥
//
// 业务未添加报错，所以如果获取公钥失败，返回空字符串和 nil 错误
// ，但网络层错误会返回非 nil 错误
func (s *AuthService) GetPublicKeyByCaptcha(
	ctx context.Context,
	basicUrl string,
) (string, error) {
	reqUrl, err := url.JoinPath(basicUrl, "spi", "login", "dwcookie")
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		reqUrl,
		nil,
	)
	if err != nil {
		return "", err
	}

	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("User-Agent", "okhttp/4.12.0")

	resp, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	// 读取响应体
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	var pemResponse struct {
		Code int `json:"code"`

		Data struct {
			EncryptionKey          string `json:"encryptionKey"`
			AuthenticationModeList []any  `json:"authenticationModeList"`
		} `json:"data"`

		Success bool   `json:"success"`
		Tracer  string `json:"tracer"`
		Message string `json:"message"`
		Status  int    `json:"status"`
	}

	if err := json.Unmarshal(respBody, &pemResponse); err != nil {
		return "", err
	}

	if !pemResponse.Success || pemResponse.Data.EncryptionKey == "" {
		return "", errors.New("获取公钥失败")
	}

	return pemResponse.Data.EncryptionKey, nil
}
