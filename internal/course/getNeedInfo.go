package course

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// GetUID 获取用户的 UID
func (c *CourseService) GetUID(ctx context.Context, token string) (string, error) {
	if token == "" {
		return "", ErrTokenEmpty
	}

	response, err := c.GetStudentInfo(ctx, token)
	if err != nil {
		return "", err
	}

	if response.Data.Identity.UserID == "" {
		return "", ErrUserIDEmpty
	}

	return response.Data.Identity.UserID, nil
}

type NeedInfo struct {
	Name         string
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

	var needInfos []NeedInfo
	for _, course := range response.Data {
		if course.ID == "" {
			return nil, ErrCourseIDEmpty
		}
		if course.TeachClasses[0].ID == "" {
			return nil, ErrTeachClassIDEmpty
		}
		needInfos = append(needInfos, NeedInfo{
			Name:         course.Name,
			CourseID:     course.ID,
			TeachClassID: course.TeachClasses[0].ID,
		})
	}
	return needInfos, nil
}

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

type TaskInfo struct {
	NeedInfo
	HomeworkID string
	SubStatus  int  // 0 未提交，1 已提交待批阅，3 已批改
	Status     bool // 当前能否提交
}

// GetHomeworkID 获取课程的作业 ID
func (c *CourseService) GetHomeworkID(ctx context.Context, token string, NeedInfos []NeedInfo) ([]TaskInfo, error) {
	if token == "" {
		return nil, ErrTokenEmpty
	}
	if len(NeedInfos) == 0 {
		return nil, errors.New("NeedInfos is empty")
	}

	var taskInfos []TaskInfo
	for _, needInfo := range NeedInfos {
		response, err := c.GetTaskInfo(ctx, token, needInfo.CourseID)
		if err != nil {
			return nil, err
		}
		if len(response.Data) == 0 {
			return nil, fmt.Errorf("课程 %s 的班级 %s 没有作业", needInfo.CourseID, needInfo.TeachClassID)
		}
		for _, homework := range response.Data {
			if homework.HomeworkID == "" {
				return nil, fmt.Errorf("课程 %s 的班级 %s 的作业 ID 为空", needInfo.CourseID, needInfo.TeachClassID)
			}
			taskInfo := TaskInfo{
				NeedInfo:   needInfo,
				HomeworkID: homework.HomeworkID,
				SubStatus:  homework.DelaySubmit,
				Status:     false, // 默认不允许提交，后续根据截止时间和延时提交判断
			}
			if homework.EndTime == 0 {
				taskInfo.Status = true // 没有截止时间的作业，平台允许提交
			}
			if homework.DelaySubmit == 1 {
				if homework.DelaySubmitExtendedTime <= 0 {
					taskInfo.Status = true // 开启延时提交且不限时长的作业，平台允许提交
				} else if time.Now().UnixMilli() < homework.EndTime+int64(homework.DelaySubmitExtendedTime) {
					taskInfo.Status = true // 开启延时提交且未超过截止时间的作业，平台允许提交
				}
			} else if time.Now().UnixMilli() < homework.EndTime {
				taskInfo.Status = true // 未开启延时提交且未超过截止时间的作业，平台允许提交
			}
			taskInfos = append(taskInfos, taskInfo)
		}
	}

	return taskInfos, nil
}

type HomeworkInfo struct {
	TaskInfo
	QuestionID string
	QsnType    int
	IsAnswer   int
}

// GetQuestionID 获取作业的题目 ID 和题型及作答状态
func (c *CourseService) GetQuestionIDAndStatus(ctx context.Context, token string, taskInfos []TaskInfo) ([]HomeworkInfo, error) {
	if token == "" {
		return nil, ErrTokenEmpty
	}
	if len(taskInfos) == 0 {
		return nil, errors.New("taskInfos is empty")
	}

	var homeworkInfos []HomeworkInfo
	for _, homeworkInfo := range taskInfos {
		response, err := c.GetHomeworkQuestions(ctx, token, homeworkInfo.HomeworkID)
		if err != nil {
			return nil, err
		}
		if len(response.Data) == 0 {
			return nil, fmt.Errorf("作业 %s 没有题目", homeworkInfo.HomeworkID)
		}
		for _, question := range response.Data {
			if question.ID == "" {
				return nil, fmt.Errorf("作业 %s 的题目 ID 为空", homeworkInfo.HomeworkID)
			}
			homeworkInfos = append(homeworkInfos, HomeworkInfo{
				TaskInfo:   homeworkInfo,
				QuestionID: question.ID,
				QsnType:    question.QsnType,
				IsAnswer:   question.IsAnswer,
			})
		}
	}
	return homeworkInfos, nil
}

type QuestionInfo struct {
	HomeworkInfo
	TitleText string
	Options   []Option
}

// GetQuestionInfo 逐题读详情，把题干和选项打包成 QuestionInfo
func (c *CourseService) GetQuestionInfo(ctx context.Context, token string, homeworkInfos []HomeworkInfo) ([]QuestionInfo, error) {
	if token == "" {
		return nil, ErrTokenEmpty
	}
	if len(homeworkInfos) == 0 {
		return nil, errors.New("homeworkInfos is empty")
	}

	questionInfos := make([]QuestionInfo, 0, len(homeworkInfos))
	for _, homeworkInfo := range homeworkInfos {
		detail, err := c.GetQuestionDetail(ctx, token, homeworkInfo.QsnType, homeworkInfo.QuestionID)
		if err != nil {
			return nil, err
		}

		questionInfo := QuestionInfo{
			HomeworkInfo: homeworkInfo,
		}

		switch v := detail.(type) {
		case SingleChoiceQuestion:
			questionInfo.TitleText = v.TitleText
			questionInfo.Options = v.Options

		case MultiChoiceQuestion:
			questionInfo.TitleText = v.TitleText
			questionInfo.Options = v.Options

		case TrueFalseQuestion:
			questionInfo.TitleText = v.TitleText

		case FillBlankQuestion:
			questionInfo.TitleText = v.TitleText

		case ShortAnswerQuestion:
			questionInfo.TitleText = v.TitleText

		default:
			return nil, ErrUnsupportedQsnType
		}

		questionInfos = append(questionInfos, questionInfo)
	}

	return questionInfos, nil
}

func (c *CourseService) FinishHomework(ctx context.Context, token string, AItoken string, QuestionInfos []QuestionInfo) error {
	if token == "" {
		return ErrTokenEmpty
	}
	if len(QuestionInfos) == 0 {
		return errors.New("QuestionInfos is empty")
	}

	for _, questionInfo := range QuestionInfos {
		if questionInfo.IsAnswer != 0 {
			continue
		}
		answer, err := c.askAndParse(ctx, AItoken, questionInfo.TitleText, questionInfo.Options, questionInfo.QsnType)
		if err != nil {
			return err
		}
		if err := c.PutAnswer(ctx, token, questionInfo.QuestionID, answer); err != nil {
			return err
		}
	}
	return nil
}
