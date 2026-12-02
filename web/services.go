package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/lipcoder/uplus/internal/app"
	"github.com/lipcoder/uplus/internal/auth"
	"github.com/lipcoder/uplus/internal/course"
)

// passwordAuth 把 *auth.AuthService 适配成 worker 使用的两返回值接口。
// 认证服务同时返回 refresh token，但数据库还没有保存它的字段，这里直接丢弃。
type passwordAuth struct {
	service *auth.AuthService
}

func (a passwordAuth) AuthWithPassword(ctx context.Context, phone, password string) (string, error) {
	token, _, err := a.service.AuthWithPassword(ctx, phone, password)
	return token, err
}

// courseClient 复用 internal/course 的签到查询，只负责把 course 包的错误翻译成
// worker 依赖的 app 错误，请求与解析全部交给 internal/course。
type courseClient struct {
	*course.CourseService
}

func newCourseClient(client *http.Client, basicUrl string) *courseClient {
	return &courseClient{CourseService: course.NewCourse(client, basicUrl)}
}

// GetCourseSignInStatusAndID 返回是否开启签到以及签到 ID。
func (c *courseClient) GetCourseSignInStatusAndID(ctx context.Context, token string) (bool, string, error) {
	open, id, err := c.CourseService.GetCourseSignInStatusAndID(ctx, token)
	switch {
	case err == nil:
		if open && id == "" {
			return false, "", errors.New("课程签到 ID 为空")
		}
		return open, id, nil
	case errors.Is(err, course.ErrTokenExpired), errors.Is(err, course.ErrTokenEmpty):
		return false, "", fmt.Errorf("%w: %w", app.ErrTokenInvalid, err)
	case errors.Is(err, course.ErrCourseIDEmpty), errors.Is(err, course.ErrTeachClassIDEmpty):
		// 课程列表为空：没有课程也就没有签到。
		return false, "", nil
	default:
		return false, "", err
	}
}

// GetCourseSignInInfo 返回签到码和签到剩余时间。
func (c *courseClient) GetCourseSignInInfo(ctx context.Context, token, courseSignInID string) (string, int, error) {
	code, remaining, err := c.CourseService.GetCourseSignInInfo(ctx, token, courseSignInID)
	if err != nil && (errors.Is(err, course.ErrTokenExpired) || errors.Is(err, course.ErrTokenEmpty)) {
		return "", 0, fmt.Errorf("%w: %w", app.ErrTokenInvalid, err)
	}
	return code, remaining, err
}
