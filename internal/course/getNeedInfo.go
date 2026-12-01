package course

import (
	"context"
	"errors"
	"fmt"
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
			CourseID:     course.ID,
			TeachClassID: course.TeachClasses[0].ID,
		})
	}
	return needInfos, nil
}

type TaskInfo struct {
	NeedInfo
	HomeworkID string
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
			taskInfos = append(taskInfos, TaskInfo{
				NeedInfo:   needInfo,
				HomeworkID: homework.HomeworkID,
			})
		}
	}

	return taskInfos, nil
}

type HomeworkInfo struct {
	TaskInfo
	QuestionID string
	QsnType    int
	IsAnswer   bool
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
