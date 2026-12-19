package course

import (
	"context"
	"fmt"
)

// GetUID 获取用户的 UID
func (c *CourseService) GetUID(ctx context.Context, token string) (string, string, error) {
	if token == "" {
		return "", "", ErrTokenEmpty
	}

	response, err := c.GetStudentInfo(ctx, token)
	if err != nil {
		return "", "", err
	}

	if response.Data.Identity.UserID == "" {
		return "", "", ErrUserIDEmpty
	}

	return response.Data.Identity.UserID, response.Data.Identity.Username, nil
}

// NeedInfo 是一门课程的基础信息，一个 NeedInfo 对应一个科目
type NeedInfo struct {
	CourseName   string
	CourseID     string
	TeachClassID string
}

// GetTIDCID 获取课程的 TeachClassID 和 CourseID
func (c *CourseService) GetTIDCID(ctx context.Context, token string) ([]NeedInfo, error) {
	if token == "" {
		return nil, ErrTokenEmpty
	}

	response, err := c.GetCourseInfo(ctx, token)
	if err != nil {
		return nil, err
	}

	if len(response.Data) == 0 {
		return nil, fmt.Errorf("%w,%w", ErrCourseIDEmpty, ErrTeachClassIDEmpty)
	}

	needInfos := make([]NeedInfo, 0, len(response.Data))
	for _, course := range response.Data {
		if course.ID == "" {
			return nil, ErrCourseIDEmpty
		}
		info := NeedInfo{CourseName: course.Name, CourseID: course.ID}
		if len(course.TeachClasses) > 0 {
			info.TeachClassID = course.TeachClasses[0].ID
		}
		needInfos = append(needInfos, info)
	}
	return needInfos, nil
}
