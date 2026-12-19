package sign

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/lipcoder/uplus/internal/course"
)

const signInPollInterval = 2 * time.Second

type SignIn struct {
	client   *http.Client
	basicUrl string
}

func NewSignInService(client *http.Client, basicUrl string) *SignIn {
	return &SignIn{client: client, basicUrl: basicUrl}
}

// SignInState 是自动签到过程中返回的状态
type SignInState struct {
	Status    string
	SignInID  string
	Code      string
	Remaining int
	Countdown bool
	Signed    bool
}

// AutoSignIn 在内部循环检查签到，发现签到后等到剩余时间降到 seconds 秒时完成签到
// 签到成功后继续等待下一次签到。channel 由调用方创建并维护，本函数只负责写入状态
// 不会关闭 channel；token 过期等错误会直接返回并退出，由调用方更新 token 后重新启动
func (s *SignIn) AutoSignIn(ctx context.Context, token string, seconds int, states chan<- SignInState) error {
	if token == "" {
		return course.ErrTokenEmpty
	}
	send := func(state SignInState) bool {
		select {
		case states <- state:
			return true
		case <-ctx.Done():
			return false
		}
	}

	signedID := ""
	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		// 1. 查询当前是否有签到以及签到 ID
		open, signInID, err := s.GetCourseSignInStatusAndID(ctx, token)
		if err != nil {
			return err
		}
		if !open || signInID == "" {
			if !send(SignInState{Status: "等待课程签到"}) {
				return ctx.Err()
			}
			if err := sleepWithContext(ctx, signInPollInterval); err != nil {
				return err
			}
			continue
		}
		if signInID == signedID {
			if err := sleepWithContext(ctx, signInPollInterval); err != nil {
				return err
			}
			continue
		}

		// 2. 获取签到码和剩余时间，每次轮询都直接检查是否到了可签到的秒数
		code, remaining, err := s.GetCourseSignInInfo(ctx, token, signInID)
		if err != nil {
			return err
		}
		if remaining <= 0 && code != "200" {
			if !send(SignInState{
				Status:    "本次签到已结束",
				SignInID:  signInID,
				Code:      code,
				Remaining: remaining,
			}) {
				return ctx.Err()
			}
			if err := sleepWithContext(ctx, signInPollInterval); err != nil {
				return err
			}
			continue
		}
		if remaining > seconds {
			if !send(SignInState{
				Status:    fmt.Sprintf("等待签到：%d 秒后执行", remaining-seconds),
				SignInID:  signInID,
				Code:      code,
				Remaining: remaining,
				Countdown: true,
			}) {
				return ctx.Err()
			}
			if err := sleepWithContext(ctx, signInPollInterval); err != nil {
				return err
			}
			continue
		}

		// 3. 提交签到
		if !send(SignInState{Status: "正在签到", SignInID: signInID, Code: code}) {
			return ctx.Err()
		}
		ok, err := s.SignIn(ctx, token, signInID, code)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("签到失败，稍后重试")
		}
		signedID = signInID
		if !send(SignInState{
			Status:   "签到成功",
			SignInID: signInID,
			Code:     code,
			Signed:   true,
		}) {
			return ctx.Err()
		}
		if err := sleepWithContext(ctx, signInPollInterval); err != nil {
			return err
		}
	}
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (s *SignIn) SignIn(ctx context.Context, Token string, CourseSignInID string, CodeDistance string) (bool, error) {

	if CourseSignInID == "" {
		return false, course.ErrCourseIDEmpty
	}

	// 查询参数走 RawQuery，避免 "?" 被 url.JoinPath 转义成 "%3F" 进入路径。
	reqUrl, err := url.Parse(s.basicUrl)
	if err != nil {
		return false, err
	}
	reqUrl = reqUrl.JoinPath("api", "course", "clock_in", "study")
	query := reqUrl.Query()
	query.Set("signInId", CourseSignInID)
	if CodeDistance != "" && CodeDistance != "200" {
		query.Set("codeDistance", CodeDistance)
	}
	reqUrl.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqUrl.String(), nil)
	if err != nil {
		return false, err
	}

	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("X-Access-Token", Token)
	req.Header.Set("Cookie", "SESSION="+Token)
	req.Header.Set("User-Agent", "okhttp/4.12.0")

	resp, err := s.client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return false, err
	}

	type SignInResponse struct {
		Code    int  `json:"code"`
		Data    bool `json:"data"`
		Success bool `json:"success"`
		Status  int  `json:"status"`
	}

	var signInResponse SignInResponse
	if err := json.Unmarshal(body, &signInResponse); err != nil {
		return false, err
	}

	return signInResponse.Data, nil
}

// GetCourseSignInStatusAndID 获取课程的签到状态和签到 ID
func (s *SignIn) GetCourseSignInStatusAndID(ctx context.Context, token string) (bool, string, error) {
	if token == "" {
		return false, "", course.ErrTokenEmpty
	}

	response, err := course.GetCourseInfo(ctx, s.client, s.basicUrl, token)
	if err != nil {
		return false, "", err
	}

	if len(response.Data) == 0 {
		return false, "", nil
	}

	for _, course := range response.Data {
		if course.CourseSignInOpen {
			return true, course.CourseSignInID, nil
		}
	}
	return false, "", nil
}

// GetCourseSignInInfo 获取课程的签到码和签到剩余时间
func (s *SignIn) GetCourseSignInInfo(ctx context.Context, token string, courseSignInID string) (string, int, error) {
	if token == "" {
		return "", 0, course.ErrTokenEmpty
	}
	if courseSignInID == "" {
		return "", 0, course.ErrCourseIDEmpty
	}

	response, err := course.GetCourseSignInResponse(ctx, s.client, s.basicUrl, token, courseSignInID)
	if err != nil {
		return "", 0, err
	}

	return response.Data.CodeDistance, response.Data.RemainingTime, nil
}
