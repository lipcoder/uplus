package app

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
)

type Account struct {
	Phone    string
	Password string
	Token    string
}

var (
	ErrBuildRequest = errors.New("构建请求失败")     // ErrBuildRequest 表示登录请求无法完成构建。
	ErrHTTPRequest  = errors.New("HTTP 请求失败")  // ErrHTTPRequest 表示登录接口请求或响应读取失败。
	ErrJSONParse    = errors.New("解析 JSON 失败") // ErrJSONParse 表示登录接口响应无法解析。
)

var (
	ErrTokenNill    = errors.New("token 为空") // ErrTokenNill 表示 token 为空。
	ErrTokenInvalid = errors.New("token 无效") // ErrTokenInvalid 表示 token 过期或无效。
)

var (
	ErrParseCourseInfoFailed = errors.New("解析课程信息异常") // ErrParseCourseInfoFailed 表示解析课程信息异常。
	CourseSignInNill         = errors.New("课程暂无签到")   // CourseSignInNill 表示暂无课程签到信息。
)

var (
	ErrNonJSONResponse = errors.New("接口未返回 JSON") // ErrNonJSONResponse 表示请求打到了错误的地址（例如前端页面）。
	ErrHTTPStatus      = errors.New("接口状态码异常")    // ErrHTTPStatus 表示接口返回了非 2xx 状态码。
)

// CheckJSONResponse 在解析前校验响应：401 映射为 ErrTokenInvalid 以便上层重新登录，
// 非 JSON 或非 2xx 则带出状态码、Content-Type 和响应片段，避免再次出现
// "invalid character '<' looking for beginning of value" 这种无从下手的报错。
func CheckJSONResponse(resp *http.Response, body []byte) error {
	if resp.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("%w: status=401", ErrTokenInvalid)
	}
	contentType := resp.Header.Get("Content-Type")
	if !strings.Contains(contentType, "json") {
		return fmt.Errorf("%w: status=%d content-type=%q body=%.160q", ErrNonJSONResponse, resp.StatusCode, contentType, body)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%w: status=%d body=%.160q", ErrHTTPStatus, resp.StatusCode, body)
	}
	return nil
}
