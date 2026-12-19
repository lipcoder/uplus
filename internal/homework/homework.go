package homework

import (
	"context"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/lipcoder/uplus/internal/course"
)

var (
	ErrHoweworkEmpty = errors.New("本课程没有作业")
)

// HomeworkService 负责查询与提交作业
type HomeworkService struct {
	client   *http.Client
	basicUrl string
	answer   *AnswerService
	logger   *slog.Logger
}

func NewHomeworkService(client *http.Client, basicUrl string, logger ...*slog.Logger) *HomeworkService {
	h := &HomeworkService{
		client:   client,
		basicUrl: basicUrl,
		answer:   NewAnswerService(client),
		logger:   slog.Default(),
	}
	if len(logger) > 0 && logger[0] != nil {
		h.logger = logger[0]
	}
	return h
}

// TaskInfo 结构体用于存储课程的作业信息，包括课程的必要信息、作业 ID、提交状态和当前能否提交的状态
type TaskInfo struct {
	course.NeedInfo
	HomeworkName      string // 作业名称（homeworkDTO.name）
	HomeworkID        string // 作业 ID（homeworkDTO.id），用于拉题目
	HomeworkPublishID string // 发布记录 ID（published.id），用于交卷
	SubStatus         int    // 0 未提交，1 已提交待批阅，3 已批改
	Status            bool   // 当前能否提交
}

// describe 返回完整的课程定位信息，便于错误输出直接溯源
func describeNeedInfo(n course.NeedInfo) string {
	name := n.CourseName
	if name == "" {
		name = n.CourseID
	}
	return fmt.Sprintf("课程「%s」(courseId=%s, teachClassId=%s)", name, n.CourseID, n.TeachClassID)
}

func (t TaskInfo) describe() string {
	name := t.HomeworkName
	if name == "" {
		name = t.HomeworkID
	}
	return fmt.Sprintf("%s 作业「%s」(homeworkId=%s, publishId=%s)",
		describeNeedInfo(t.NeedInfo), name, t.HomeworkID, t.HomeworkPublishID)
}

// GetHomeworkID 获取一门课程下的作业列表
func (c *HomeworkService) GetHomeworkID(ctx context.Context, token string, needInfo course.NeedInfo) ([]TaskInfo, error) {
	if token == "" {
		return nil, course.ErrTokenEmpty
	}
	if needInfo.CourseID == "" {
		return nil, course.ErrCourseIDEmpty
	}

	nowMillis := time.Now().UnixMilli()
	response, err := course.GetTaskInfo(ctx, c.client, c.basicUrl, token, needInfo.CourseID)
	if err != nil {
		return nil, fmt.Errorf("%s 查询作业列表失败: %w", describeNeedInfo(needInfo), err)
	}

	taskInfos := make([]TaskInfo, 0, len(response.Data))
	for i, homework := range response.Data {
		if homework.HomeworkID == "" {
			return nil, fmt.Errorf("%s 第 %d 个作业的 homeworkId 为空(name=%q, publishId=%s)",
				describeNeedInfo(needInfo), i+1, homework.HomeworkDTO.Name, homework.ID)
		}
		if homework.ID == "" {
			return nil, fmt.Errorf("%s 作业「%s」的发布 ID 为空(homeworkId=%s)",
				describeNeedInfo(needInfo), homework.HomeworkDTO.Name, homework.HomeworkID)
		}
		// 没有截止时间，或还没到截止时间；已截止的作业只有老师开启补交才允许提交
		canSubmit := homework.EndTime == 0 || nowMillis < homework.EndTime
		if !canSubmit && homework.DelaySubmit == 1 {
			canSubmit = homework.DelaySubmitExtendedTime <= 0 ||
				nowMillis < homework.EndTime+int64(homework.DelaySubmitExtendedTime)
		}
		taskInfos = append(taskInfos, TaskInfo{
			NeedInfo:          needInfo,
			HomeworkName:      homework.HomeworkDTO.Name,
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
	OrderNumber int
	QuestionID  string
	QsnType     int
	IsAnswer    int
}

func (h HomeworkInfo) describe() string {
	number := "题目"
	if h.OrderNumber > 0 {
		number = fmt.Sprintf("第 %d 题", h.OrderNumber)
	}
	return fmt.Sprintf("%s %s[%s](questionId=%s, qsnType=%d)",
		h.TaskInfo.describe(), number, questionTypeName(h.QsnType), h.QuestionID, h.QsnType)
}

func questionTypeName(qsnType int) string {
	switch qsnType {
	case 1:
		return "单选"
	case 2:
		return "多选"
	case 3:
		return "判断"
	case 6:
		return "填空"
	case 7:
		return "简答"
	default:
		return "其他"
	}
}

// GetQuestionID 获取作业的题目 ID 和题型及作答状态
func (c *HomeworkService) GetQuestionIDAndStatus(ctx context.Context, token string, taskInfos []TaskInfo) ([]HomeworkInfo, error) {
	if token == "" {
		return nil, course.ErrTokenEmpty
	}
	if len(taskInfos) == 0 {
		return nil, errors.New("taskInfos is empty")
	}

	var homeworkInfos []HomeworkInfo
	for _, taskInfo := range taskInfos {
		response, err := course.GetHomeworkQuestions(ctx, c.client, c.basicUrl, token, taskInfo.HomeworkID)
		if err != nil {
			return nil, fmt.Errorf("%s 查询题目列表失败: %w", taskInfo.describe(), err)
		}
		// 没有题目的作业（例如占位作业）直接跳过，不算读取失败
		for i, question := range response.Data {
			if question.ID == "" {
				return nil, fmt.Errorf("%s 第 %d 个题目的 questionId 为空", taskInfo.describe(), i+1)
			}
			homeworkInfos = append(homeworkInfos, HomeworkInfo{
				TaskInfo:    taskInfo,
				OrderNumber: question.OrderNumber,
				QuestionID:  question.ID,
				QsnType:     question.QsnType,
				IsAnswer:    question.IsAnswer,
			})
		}
	}
	return homeworkInfos, nil
}

// QuestionInfo 结构体用于存储课程的题目信息，包括作业题目信息、题干文本和选项
type QuestionInfo struct {
	HomeworkInfo
	TitleText string
	Options   []course.Option
}

func (q QuestionInfo) describe() string {
	title := strings.Join(strings.Fields(htmlToText(q.TitleText)), " ")
	if title == "" {
		return q.HomeworkInfo.describe()
	}
	if runes := []rune(title); len(runes) > 40 {
		title = string(runes[:40]) + "…"
	}
	return fmt.Sprintf("%s 题干「%s」", q.HomeworkInfo.describe(), title)
}

// GetQuestionInfo 逐题读详情，把题干和选项打包成 QuestionInfo
func (c *HomeworkService) GetQuestionInfo(ctx context.Context, token string, homeworkInfos []HomeworkInfo) ([]QuestionInfo, error) {
	if token == "" {
		return nil, course.ErrTokenEmpty
	}
	if len(homeworkInfos) == 0 {
		return nil, errors.New("homeworkInfos is empty")
	}

	questionInfos := make([]QuestionInfo, 0, len(homeworkInfos))
	for _, homeworkInfo := range homeworkInfos {
		detail, err := course.GetQuestionDetail(ctx, c.client, c.basicUrl, token, homeworkInfo.QsnType, homeworkInfo.QuestionID)
		if err != nil {
			return nil, fmt.Errorf("%s 读取题目详情失败: %w", homeworkInfo.describe(), err)
		}

		questionInfo := QuestionInfo{
			HomeworkInfo: homeworkInfo,
		}

		switch v := detail.(type) {
		case course.SingleChoiceQuestion:
			questionInfo.TitleText = v.TitleText
			questionInfo.Options = v.Options

		case course.MultiChoiceQuestion:
			questionInfo.TitleText = v.TitleText
			questionInfo.Options = v.Options

		case course.TrueFalseQuestion:
			questionInfo.TitleText = v.TitleText

		case course.FillBlankQuestion:
			questionInfo.TitleText = v.TitleText

		case course.ShortAnswerQuestion:
			questionInfo.TitleText = v.TitleText

		default:
			return nil, fmt.Errorf("%s 不被支持的题型: %w", homeworkInfo.describe(), course.ErrUnsupportedQsnType)
		}

		questionInfos = append(questionInfos, questionInfo)
	}

	return questionInfos, nil
}

// FinishHomework 答完未作答的题目后交卷
func (c *HomeworkService) FinishHomework(
	ctx context.Context,
	token string,
	AItoken string,
	task TaskInfo,
	QuestionInfos []QuestionInfo,
) error {
	if token == "" {
		return course.ErrTokenEmpty
	}
	if task.HomeworkPublishID == "" {
		return fmt.Errorf("%s: %w", task.describe(), course.ErrHomeworkPublishIDEmpty)
	}

	for _, questionInfo := range QuestionInfos {
		if questionInfo.IsAnswer != 0 {
			continue
		}
		answer, err := c.answer.askAndParse(ctx, AItoken, questionInfo.TitleText, questionInfo.Options, questionInfo.QsnType)
		if err != nil {
			return fmt.Errorf("%s AI 作答失败: %w", questionInfo.describe(), err)
		}
		userAnswer, err := formatAnswer(answer)
		if err != nil {
			return fmt.Errorf("%s 格式化答案失败: %w", questionInfo.describe(), err)
		}
		if err := course.PutAnswer(ctx, c.client, c.basicUrl, token, questionInfo.QuestionID, userAnswer); err != nil {
			return fmt.Errorf("%s 提交答案失败: %w", questionInfo.describe(), err)
		}
	}
	if err := course.SubmitHomework(ctx, c.client, c.basicUrl, token, task.HomeworkPublishID); err != nil {
		return fmt.Errorf("%s 交卷失败: %w", task.describe(), err)
	}
	return nil
}

// formatAnswer 把 AI 返回的答案结构转换成平台接口需要的字符串格式。
func formatAnswer(answer any) (string, error) {
	switch v := answer.(type) {
	case ChoiceAnswer:
		return strings.Join(v.Letters, ""), nil
	case JudgeAnswer:
		if v.Value {
			return "true", nil
		}
		return "false", nil
	case BlankAnswer:
		return strings.Join(v.Blanks, "@@@"), nil
	case TextAnswer:
		escaped := strings.ReplaceAll(html.EscapeString(v.Text), "\n", "<br>")
		return "<p>" + escaped + "</p>", nil
	default:
		return "", fmt.Errorf("unsupported answer type %T", answer)
	}
}
