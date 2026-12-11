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

// NeedInfo 结构体用于存储课程的必要信息，包括课程名称、课程 ID 和班级 ID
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

// TaskInfo 结构体用于存储课程的作业信息，包括课程的必要信息、作业 ID、提交状态和当前能否提交的状态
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

// FinishHomework 遍历题目列表，调用 AI 接口获取答案并提交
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
