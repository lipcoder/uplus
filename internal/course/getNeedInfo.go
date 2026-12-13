package course

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

var (
	ErrHoweworkEmpty   = errors.New("本课程没有作业")
	ErrExperimentEmpty = errors.New("本课程没有实验")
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

// GetOtherUIDByGetAllExperimentInfo 收集一个教学班所有实验报告里的学生 UID
func (c *CourseService) GetOtherUIDByGetAllExperimentInfo(ctx context.Context, token string, teachClassID string) ([]string, error) {
	if token == "" {
		return nil, ErrTokenEmpty
	}
	if teachClassID == "" {
		return nil, ErrTeachClassIDEmpty
	}
	response, err := c.GetAllExperimentInfo(ctx, token, teachClassID)
	if err != nil {
		return nil, err
	}
	if len(response.Data.Rows) == 0 {
		return nil, ErrExperimentEmpty
	}

	seen := make(map[string]bool)
	UIDs := make([]string, 0)
	for _, row := range response.Data.Rows {
		for _, report := range row.ExperimentReports {
			if report.UserID == "" || seen[report.UserID] {
				continue
			}
			seen[report.UserID] = true
			UIDs = append(UIDs, report.UserID)
		}
	}
	return UIDs, nil
}

// NeedInfo 是一门课程的基础信息，一个 NeedInfo 对应一个科目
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

	needInfos := make([]NeedInfo, 0, len(response.Data))
	for _, course := range response.Data {
		if course.ID == "" {
			return nil, ErrCourseIDEmpty
		}
		info := NeedInfo{Name: course.Name, CourseID: course.ID}
		if len(course.TeachClasses) > 0 {
			info.TeachClassID = course.TeachClasses[0].ID
		}
		needInfos = append(needInfos, info)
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

type ExperimentFileInfo struct {
	NeedInfo
	ExperimentName       string
	PersonExperimentInfo []PersonExperimentInfo
}

type PersonExperimentInfo struct {
	UserID       string
	ReportFileID string
}

// GetExperimentFile 下载实验报告文件，保存到本地，并根据文件内容判断文件类型（PDF 或 DOCX），然后重命名文件。
func (c *CourseService) GetExperimentFile(ctx context.Context, token string, teachID string, UID string) error {
	if token == "" {
		return ErrTokenEmpty
	}
	if teachID == "" {
		return ErrTeachClassIDEmpty
	}
	if UID == "" {
		return ErrUserIDEmpty
	}

	response, err := c.GetExperimentInfo(ctx, token, teachID, UID)
	if err != nil {
		return err
	}

	if len(response.Data.Rows) == 0 {
		return ErrExperimentEmpty
	}

	for _, row := range response.Data.Rows {
		if len(row.ExperimentReports) == 0 {
			return fmt.Errorf("没有实验报告文件")
		}
		FilePath := fmt.Sprintf("./data/%s_%s", row.Experiment.Name, row.ExperimentReports[0].ReportFileID)
		bytes, err := c.DownloadExperimentReport(ctx, token, row.ExperimentReports[0].ReportFileID, FilePath)
		if err != nil {
			return err
		}
		if bytes == 0 {
			return fmt.Errorf("文件下载失败")
		}
		FileExt, err := DetectFileExt(FilePath)
		if err != nil {
			return err
		}
		newFilePath := FilePath + FileExt
		if err := os.Rename(FilePath, newFilePath); err != nil {
			return err
		}
	}
	return nil
}

func DetectFileExt(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	head := make([]byte, 1024)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	if bytes.Contains(head, []byte("%PDF-")) {
		return ".pdf", nil
	}

	// 非 PDF，读全量判断 docx
	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", err
	}
	return DetectExt(data) // 这里会走 zip 分支
}

// DetectExt 检测文件类型，返回文件扩展名（.pdf 或 .docx），无法识别时返回错误。
func DetectExt(data []byte) (string, error) {
	head := data
	if len(head) > 1024 {
		head = head[:1024]
	}
	if bytes.Contains(head, []byte("%PDF-")) {
		return ".pdf", nil
	}
	if zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err == nil {
		for _, f := range zr.File {
			if f.Name == "word/document.xml" {
				return ".docx", nil
			}
		}
	}
	return "", errors.New("无法识别文件类型")
}
