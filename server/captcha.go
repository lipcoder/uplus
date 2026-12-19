package server

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/lipcoder/uplus/internal/auth"
)

// 验证码发送限制：既能防止误触重复发送，也能防止接口被刷短信。
const (
	captchaCooldown     = 60 * time.Second // 同一手机号两次发送的最小间隔
	captchaPhoneWindow  = time.Hour        // 同一手机号的统计窗口
	captchaPhoneLimit   = 5                // 同一手机号每个窗口最多发送次数
	captchaGlobalWindow = 5 * time.Minute  // 全站统计窗口
	captchaGlobalLimit  = 10               // 全站每个窗口最多发送次数
)

// ErrCaptchaTooFrequent 表示验证码发送太频繁，需要稍后再试。
var ErrCaptchaTooFrequent = errors.New("验证码发送太频繁")

// ErrInvalidPhone 表示用于验证码登录的手机号格式不正确。
var ErrInvalidPhone = errors.New("手机号格式不正确")

// captchaLimiter 在内存里记录验证码发送时间，限制发送频率。
type captchaLimiter struct {
	mu      sync.Mutex
	byPhone map[string][]time.Time
	global  []time.Time
}

// take 检查并占用一次发送名额；失败时返回包装了 ErrCaptchaTooFrequent 的错误。
func (l *captchaLimiter) take(phone string, now time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.byPhone == nil {
		l.byPhone = make(map[string][]time.Time)
	}

	phoneSends := keepRecent(l.byPhone[phone], now.Add(-captchaPhoneWindow))
	if n := len(phoneSends); n > 0 {
		if wait := captchaCooldown - now.Sub(phoneSends[n-1]); wait > 0 {
			return fmt.Errorf("%w，请 %s后再试", ErrCaptchaTooFrequent, formatWait(wait))
		}
	}
	if len(phoneSends) >= captchaPhoneLimit {
		return fmt.Errorf("%w，同一手机号 %d 分钟内最多发送 %d 次", ErrCaptchaTooFrequent, int(captchaPhoneWindow/time.Minute), captchaPhoneLimit)
	}
	global := keepRecent(l.global, now.Add(-captchaGlobalWindow))
	if len(global) >= captchaGlobalLimit {
		return fmt.Errorf("%w，发送次数过多，请稍后再试", ErrCaptchaTooFrequent)
	}

	l.byPhone[phone] = append(phoneSends, now)
	l.global = append(global, now)
	return nil
}

// release 在平台发送失败时退回已占用的名额。
func (l *captchaLimiter) release(phone string, at time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.byPhone[phone] = removeTime(l.byPhone[phone], at)
	l.global = removeTime(l.global, at)
}

func keepRecent(list []time.Time, since time.Time) []time.Time {
	i := 0
	for i < len(list) && !list[i].After(since) {
		i++
	}
	return list[i:]
}

func removeTime(list []time.Time, at time.Time) []time.Time {
	for i := len(list) - 1; i >= 0; i-- {
		if list[i].Equal(at) {
			return append(list[:i], list[i+1:]...)
		}
	}
	return list
}

// formatWait 把等待时长换成人能读的文字。
func formatWait(d time.Duration) string {
	seconds := int((d + time.Second - 1) / time.Second)
	if seconds >= 60 {
		return fmt.Sprintf("%d 分钟", (seconds+59)/60)
	}
	return fmt.Sprintf("%d 秒", seconds)
}

// validCaptchaPhone 校验验证码登录用的手机号。
// 短信接口固定 callingCode=86，所以这里只接受 11 位数字的大陆手机号。
func validCaptchaPhone(phone string) (string, error) {
	phone = strings.TrimSpace(phone)
	if phone == "" {
		return "", errors.New("手机号不能为空")
	}
	if len(phone) != 11 {
		return "", fmt.Errorf("%w，现在只支持 11 位大陆手机号", ErrInvalidPhone)
	}
	for _, r := range phone {
		if r < '0' || r > '9' {
			return "", fmt.Errorf("%w，现在只支持 11 位大陆手机号", ErrInvalidPhone)
		}
	}
	return phone, nil
}

// SendCaptcha 给手机号发送登录验证码，并对发送频率做限制。
func (s *Server) SendCaptcha(ctx context.Context, phone string) error {
	phone, err := validCaptchaPhone(phone)
	if err != nil {
		return err
	}

	now := time.Now()
	if err := s.captcha.take(phone, now); err != nil {
		return err
	}
	if err := s.auth.PostCaptcha(ctx, phone); err != nil {
		s.captcha.release(phone, now)
		return fmt.Errorf("发送验证码失败: %w", err)
	}
	return nil
}

// AddPersonWithCaptcha 用手机号和短信验证码认证并保存账号。
// 验证码登录不保存密码；手机号已存在时只更新 token，不影响原来保存的密码。
func (s *Server) AddPersonWithCaptcha(ctx context.Context, phone, captcha string) (PersonView, error) {
	phone, err := validCaptchaPhone(phone)
	if err != nil {
		return PersonView{}, err
	}
	captcha = strings.TrimSpace(captcha)
	if captcha == "" {
		return PersonView{}, errors.New("验证码不能为空")
	}

	token, refreshToken, err := s.auth.AuthWithCaptcha(ctx, phone, captcha)
	if err != nil {
		if errors.Is(err, auth.ErrCaptchaNotMatch) {
			return PersonView{}, errors.New("验证码错误或已过期，请重新获取")
		}
		return PersonView{}, fmt.Errorf("验证码登录失败: %w", err)
	}

	return s.savePerson(ctx, phone, nil, token, refreshToken)
}
