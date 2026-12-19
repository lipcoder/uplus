package course

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var (
	ErrHoweworkEmpty = errors.New("本课程没有作业")
)

// TaskInfo 结构体用于存储课程的作业信息，包括课程的必要信息、作业 ID、提交状态和当前能否提交的状态
type TaskInfo struct {
	NeedInfo
	HomeworkID        string // 作业 ID（homeworkDTO.id），用于拉题目
	HomeworkPublishID string // 发布记录 ID（published.id），用于交卷
	SubStatus         int    // 0 未提交，1 已提交待批阅，3 已批改
	Status            bool   // 当前能否提交
}

// GetHomeworkID 获取一门课程下的作业列表
func (c *CourseService) GetHomeworkID(ctx context.Context, token string, needInfo NeedInfo) ([]TaskInfo, error) {
	if token == "" {
		return nil, ErrTokenEmpty
	}
	if needInfo.CourseID == "" {
		return nil, ErrCourseIDEmpty
	}

	nowMillis := time.Now().UnixMilli()
	response, err := c.GetTaskInfo(ctx, token, needInfo.CourseID)
	if err != nil {
		return nil, err
	}

	taskInfos := make([]TaskInfo, 0, len(response.Data))
	for _, homework := range response.Data {
		if homework.HomeworkID == "" {
			return nil, fmt.Errorf("课程 %s 的班级 %s 的作业 ID 为空", needInfo.CourseID, needInfo.TeachClassID)
		}
		if homework.ID == "" {
			return nil, fmt.Errorf("课程 %s 的作业 %s 的发布 ID 为空", needInfo.CourseID, homework.HomeworkID)
		}
		// 没有截止时间，或还没到截止时间；已截止的作业只有老师开启补交才允许提交
		canSubmit := homework.EndTime == 0 || nowMillis < homework.EndTime
		if !canSubmit && homework.DelaySubmit == 1 {
			canSubmit = homework.DelaySubmitExtendedTime <= 0 ||
				nowMillis < homework.EndTime+int64(homework.DelaySubmitExtendedTime)
		}
		taskInfos = append(taskInfos, TaskInfo{
			NeedInfo:          needInfo,
			HomeworkID:        homework.HomeworkID,
			HomeworkPublishID: homework.ID,
			SubStatus:         homework.HomeworkDTO.SubStatus,
			Status:            canSubmit,
		})
	}

	return taskInfos, nil
}

// HomeworkInfo 结构体用于存储课程的作业题目信息，包括作业信息、题目 ID、题型和作答状态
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
		// 没有题目的作业（例如占位作业）直接跳过，不算读取失败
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

// QuestionInfo 结构体用于存储课程的题目信息，包括作业题目信息、题干文本和选项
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

// FinishHomework 答完未作答的题目后交卷
func (c *CourseService) FinishHomework(
	ctx context.Context,
	token string,
	AItoken string,
	homeworkPublishID string,
	QuestionInfos []QuestionInfo,
) error {
	if token == "" {
		return ErrTokenEmpty
	}
	if homeworkPublishID == "" {
		return ErrHomeworkPublishIDEmpty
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
	return c.SubmitHomework(ctx, token, homeworkPublishID)
}
