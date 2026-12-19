package course

import "context"

// GetCourseSignInStatusAndID 获取课程的签到状态和签到 ID
func (c *CourseService) GetCourseSignInStatusAndID(ctx context.Context, token string) (bool, string, error) {
	if token == "" {
		return false, "", ErrTokenEmpty
	}

	response, err := c.GetCourseInfo(ctx, token)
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
func (c *CourseService) GetCourseSignInInfo(ctx context.Context, token string, courseSignInID string) (string, int, error) {
	if token == "" {
		return "", 0, ErrTokenEmpty
	}
	if courseSignInID == "" {
		return "", 0, ErrCourseIDEmpty
	}

	response, err := c.GetCourseSignInResponse(ctx, token, courseSignInID)
	if err != nil {
		return "", 0, err
	}

	return response.Data.CodeDistance, response.Data.RemainingTime, nil
}
