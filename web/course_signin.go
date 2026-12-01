package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/lipcoder/uplus/internal/app"
	"github.com/lipcoder/uplus/internal/auth"
)

// passwordAuth 把 *auth.AuthService 适配成 worker 使用的两返回值接口。
// 认证服务现在还会返回 refresh token，但数据库尚未保存该字段，这里直接丢弃。
type passwordAuth struct {
	service *auth.AuthService
}

func (a passwordAuth) AuthWithPassword(ctx context.Context, phone, password string) (string, error) {
	token, _, err := a.service.AuthWithPassword(ctx, phone, password)
	return token, err
}

// courseSignInClient 在 web 包内实现课程签到的发现与签到码查询。
// internal/course 现在只负责课程/作业数据，签到相关接口在这里单独请求。
type courseSignInClient struct {
	client   *http.Client
	basicUrl string
}

func newCourseSignInClient(client *http.Client, basicUrl string) *courseSignInClient {
	return &courseSignInClient{client: client, basicUrl: basicUrl}
}

// GetCourseSignInID 返回正在进行的课程签到 ID；没有签到则返回 app.CourseSignInNill。
func (c *courseSignInClient) GetCourseSignInID(ctx context.Context, token string) (string, error) {
	if token == "" {
		return "", fmt.Errorf("%w: %w", app.ErrTokenNill, app.ErrBuildRequest)
	}
	reqUrl, err := url.Parse(c.basicUrl)
	if err != nil {
		return "", fmt.Errorf("%w: %w", app.ErrBuildRequest, err)
	}
	reqUrl = reqUrl.JoinPath("api", "course", "courses", "v1", "study")
	query := reqUrl.Query()
	query.Set("types", "Theory,Train")
	reqUrl.RawQuery = query.Encode()

	body, err := c.get(ctx, reqUrl.String(), token)
	if err != nil {
		return "", err
	}

	var response struct {
		Code int `json:"code"`
		Data []struct {
			CourseSignInOpen bool   `json:"courseSignInOpen"`
			CourseSignInID   string `json:"courseSignInId"`
		} `json:"data"`
		Success bool `json:"success"`
		Status  int  `json:"status"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return "", fmt.Errorf("%w: %w", app.ErrParseCourseInfoFailed, err)
	}
	if !response.Success && response.Code != 2000000 {
		return "", fmt.Errorf("%w: status=%d, code=%d", app.ErrTokenInvalid, response.Status, response.Code)
	}
	for _, course := range response.Data {
		if !course.CourseSignInOpen {
			continue
		}
		if course.CourseSignInID == "" {
			return "", fmt.Errorf("%w: 课程签到 ID 为空", app.ErrParseCourseInfoFailed)
		}
		return course.CourseSignInID, nil
	}
	return "", app.CourseSignInNill
}

// GetSignInInfoAndParse 返回签到码和签到剩余时间。
func (c *courseSignInClient) GetSignInInfoAndParse(ctx context.Context, token, courseSignInID string) (string, int, error) {
	if token == "" {
		return "", 0, app.ErrTokenNill
	}
	if courseSignInID == "" {
		return "", 0, app.CourseSignInNill
	}
	reqUrl, err := url.Parse(c.basicUrl)
	if err != nil {
		return "", 0, fmt.Errorf("%w: %w", app.ErrBuildRequest, err)
	}
	reqUrl = reqUrl.JoinPath("api", "course", "clock_in", courseSignInID, "student")

	body, err := c.get(ctx, reqUrl.String(), token)
	if err != nil {
		return "", 0, fmt.Errorf("获取课程签到信息失败: %w", err)
	}

	var response struct {
		Code int `json:"code"`
		Data struct {
			CodeDistance  string `json:"codeDistance"`
			RemainingTime int    `json:"remainingTime"`
		} `json:"data"`
		Success bool `json:"success"`
		Status  int  `json:"status"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return "", 0, fmt.Errorf("解析课程签到信息失败: %w: %w", app.ErrJSONParse, err)
	}

	return response.Data.CodeDistance, response.Data.RemainingTime, nil
}

// get 统一处理签到相关请求的请求头与响应校验。
func (c *courseSignInClient) get(ctx context.Context, reqUrl, token string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqUrl, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", app.ErrBuildRequest, err)
	}
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("x-access-token", token)
	req.Header.Set("Cookie", "SESSION="+token)
	req.Header.Set("User-Agent", "okhttp/4.12.0")

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", app.ErrHTTPRequest, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", app.ErrHTTPRequest, err)
	}
	// 401 会转换成 app.ErrTokenInvalid，worker 据此重新登录。
	if err := app.CheckJSONResponse(resp, body); err != nil {
		return nil, err
	}
	return body, nil
}
