package course

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var (
	ErrTokenEmpty             = errors.New("token 为空")
	ErrTokenExpired           = errors.New("token 过期")
	ErrUserIDEmpty            = errors.New("userID 为空")
	ErrCourseIDEmpty          = errors.New("courseID 为空")
	ErrTeachClassIDEmpty      = errors.New("teachClassID 为空")
	ErrHomeworkIDEmpty        = errors.New("homeworkId 为空")
	ErrHomeworkPublishIDEmpty = errors.New("homeworkPublishId 为空")
	ErrQuestionIDEmpty        = errors.New("questionId 为空")
	ErrUnsupportedQsnType     = errors.New("不被支持的问题类型")
	ErrFileIDEmpty            = errors.New("fileID 为空")
	ErrHomeworkSubmitted      = errors.New("作业已提交")
)

// LoginResponse 对应最外层响应结构
type LoginResponse struct {
	Code    int       `json:"code"`
	Data    LoginData `json:"data"`
	Success bool      `json:"success"`
	Tracer  string    `json:"tracer"`
	Message string    `json:"message"`
	Status  int       `json:"status"`
}

// LoginData 对应 data 结构
type LoginData struct {
	Identity Identity `json:"identity"`
	Organ    Organ    `json:"organ"`
	Pms      Pms      `json:"pms"`
}

// Identity 对应用户身份信息
type Identity struct {
	Token       Token  `json:"token"`
	UserID      string `json:"userid"`
	Username    string `json:"username"`
	Mobile      string `json:"mobile"`
	CallingCode string `json:"callingCode"`
	CustomerID  string `json:"customerId"`
	ExpireAt    int64  `json:"expireAt"`
	Name        string `json:"name"`
	Sex         string `json:"sex"`
}

// Token 对应 token 结构
type Token struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
}

// Organ 对应组织机构信息
type Organ struct {
	MemberID          string `json:"memberId"`
	MemberName        string `json:"memberName"`
	OrganizedCode     string `json:"organizedCode"`
	IdentityType      string `json:"identityType"`
	IdentityTypeTitle string `json:"identityTypeTitle"`
	ID                string `json:"id"`
	Code              string `json:"code"`
	Name              string `json:"name"`
	LeafOrganID       string `json:"leafOrganId"`
	LeafOrganName     string `json:"leafOrganName"`
	LeafOrganCode     string `json:"leafOrganCode"`
	MajorName         string `json:"majorName"`
	MajorID           string `json:"majorId"`
	ClassradeName     string `json:"classradeName"`
	ClassradeID       string `json:"classradeId"`
}

// Pms 对应权限/模块信息
type Pms struct {
	Exam       int64       `json:"exam"`
	Bigdata    int64       `json:"bigdata"`
	Obe        int64       `json:"obe"`
	Attachment json.Number `json:"attachment"` // 超出 int64 上限，用 json.Number 保留原文
	Course     int64       `json:"course"`
	Grad       int64       `json:"grad"`
	Base       int64       `json:"base"`
}

// GetStudentInfo 获取学生信息，返回是否成功获取学生信息，学生ID，以及错误信息
func GetStudentInfo(
	ctx context.Context,
	client *http.Client,
	basicUrl string,
	token string,
) (LoginResponse, error) {

	if token == "" {
		return LoginResponse{}, ErrTokenEmpty
	}

	reqUrl, err := url.JoinPath(basicUrl, "api", "base", "session", "token")
	if err != nil {
		return LoginResponse{}, err
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		reqUrl,
		nil,
	)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Access-Token", token)

	resp, err := client.Do(req)
	if err != nil {
		return LoginResponse{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return LoginResponse{}, fmt.Errorf("%w: status=%d", ErrTokenExpired, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return LoginResponse{}, err
	}
	var response LoginResponse
	err = json.Unmarshal(body, &response)
	if err != nil {
		return LoginResponse{}, err
	}

	if !response.Success || response.Status != 200 || response.Data.Identity.UserID == "" {
		return LoginResponse{}, fmt.Errorf("%w: status=%d", ErrTokenExpired, resp.StatusCode)
	}

	return response, nil

}

// CourseResponse 对应最外层响应结构
type CourseResponse struct {
	Code    int      `json:"code"`
	Data    []Course `json:"data"`
	Success bool     `json:"success"`
	Tracer  string   `json:"tracer"`
	Message string   `json:"message"`
	Status  int      `json:"status"`
}

// Course 对应 data 中的课程结构
type Course struct {
	ID                string       `json:"id"`
	Name              string       `json:"name"`
	Type              string       `json:"type"`
	TypeTitle         string       `json:"typeTitle"`
	StartTime         int64        `json:"startTime"`
	EndTime           int64        `json:"endTime"`
	Creator           string       `json:"creator"`
	OrgID             string       `json:"orgId"`
	Icon              string       `json:"icon"`
	Term              string       `json:"term"`
	VideoDrag         bool         `json:"videoDrag"`
	PublicStatus      string       `json:"publicStatus"`
	PublicStatusTitle string       `json:"publicStatusTitle"`
	Focus             bool         `json:"focus"`
	TeachClasses      []TeachClass `json:"teachClasses"`
	Leader            bool         `json:"leader"`
	CourseSignInOpen  bool         `json:"courseSignInOpen"`
	CourseSignInID    string       `json:"courseSignInId"`
}

// TeachClass 对应 teachClasses 中的教学班结构
type TeachClass struct {
	CreateAt                    int64         `json:"createAt"`
	UpdateAt                    int64         `json:"updateAt"`
	CreateBy                    string        `json:"createBy"`
	UpdateBy                    string        `json:"updateBy"`
	ID                          string        `json:"id"`
	Name                        string        `json:"name"`
	CourseID                    string        `json:"courseId"`
	Code                        string        `json:"code"`
	HomeworkWeightChange        string        `json:"homeworkWeightChange"`
	HomeworkWeightChangeTitle   string        `json:"homeworkWeightChangeTitle"`
	ExperimentWeightChange      string        `json:"experimentWeightChange"`
	ExperimentWeightChangeTitle string        `json:"experimentWeightChangeTitle"`
	TeacherTeachClassModels     []interface{} `json:"teacherTeachClassModels"`
}

// GetCourseSignInInfo 获取课程所有信息
func GetCourseInfo(
	ctx context.Context,
	client *http.Client,
	basicUrl string,
	token string,
) (CourseResponse, error) {
	if token == "" {
		return CourseResponse{}, ErrTokenEmpty
	}

	raqURL, err := url.JoinPath(basicUrl, "api", "course", "courses", "v1", "study")
	if err != nil {
		return CourseResponse{}, err
	}
	raqURL += "?types=" + url.QueryEscape("Theory,Train")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raqURL, nil)
	if err != nil {
		return CourseResponse{}, err
	}

	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("x-access-token", token)
	req.Header.Set("Cookie", "SESSION="+token)
	req.Header.Set("User-Agent", "okhttp/4.12.0")

	resp, err := client.Do(req)
	if err != nil {
		return CourseResponse{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return CourseResponse{}, fmt.Errorf("%w: status=%d", ErrTokenExpired, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return CourseResponse{}, err
	}

	var courseResponse CourseResponse
	if err = json.Unmarshal(body, &courseResponse); err != nil {
		return CourseResponse{}, err
	}
	if !courseResponse.Success || courseResponse.Status != http.StatusOK {
		return CourseResponse{}, fmt.Errorf("查询课程失败: %s", courseResponse.Message)
	}

	return courseResponse, nil
}

// CourseSignInResponse 对应最外层响应结构
type CourseSignInResponse struct {
	Code    int          `json:"code"`
	Data    CourseSignIn `json:"data"`
	Success bool         `json:"success"`
	Tracer  string       `json:"tracer"`
	Message string       `json:"message"`
	Status  int          `json:"status"`
}

// CourseSignIn 对应 data 中的签到/课程活动详情
type CourseSignIn struct {
	CreateAt      int64  `json:"createAt"`
	CreateBy      string `json:"createBy"`
	ID            string `json:"id"`
	CourseID      string `json:"courseId"`
	Type          int    `json:"type"`
	CodeDistance  string `json:"codeDistance"`
	StartTime     int64  `json:"startTime"`
	EndTime       int64  `json:"endTime"`
	TimeLimit     int    `json:"timeLimit"`
	End           int    `json:"end"`
	StartYYYYMMDD string `json:"startYYYYMMDD"`
	StartHHmm     string `json:"startHHmm"`
	EndYYYYMMDD   string `json:"endYYYYMMDD"`
	EndHHmm       string `json:"endHHmm"`
	RemainingTime int    `json:"remainingTime"`
	CourseName    string `json:"courseName"`
}

func GetCourseSignInResponse(ctx context.Context, client *http.Client, basicUrl string, token string, courseSignInID string) (CourseSignInResponse, error) {
	if token == "" {
		return CourseSignInResponse{}, ErrTokenEmpty
	}

	reqUrl, err := url.JoinPath(basicUrl, "api", "course", "clock_in", courseSignInID, "student")
	if err != nil {
		return CourseSignInResponse{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqUrl, nil)
	if err != nil {
		return CourseSignInResponse{}, err
	}

	req.Header.Set("accept", "application/json, text/plain, */*")
	req.Header.Set("x-access-token", token)
	req.Header.Set("Cookie", "SESSION="+token)
	req.Header.Set("User-Agent", "okhttp/4.12.0")

	resp, err := client.Do(req)
	if err != nil {
		return CourseSignInResponse{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return CourseSignInResponse{}, fmt.Errorf("%w: status=%d", ErrTokenExpired, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return CourseSignInResponse{}, err
	}

	var courseSignInResponse CourseSignInResponse
	if err = json.Unmarshal(body, &courseSignInResponse); err != nil {
		return CourseSignInResponse{}, err
	}

	return courseSignInResponse, nil
}

// HomeworkListResponse 对应最外层响应结构
type HomeworkListResponse struct {
	Code    int            `json:"code"`
	Data    []HomeworkItem `json:"data"`
	Success bool           `json:"success"`
	Tracer  string         `json:"tracer"`
	Message string         `json:"message"`
	Status  int            `json:"status"`
}

// HomeworkItem 对应 data 数组中的每一条作业记录
type HomeworkItem struct {
	ID                          string      `json:"id"`
	CourseID                    string      `json:"courseId"`
	TeachClassID                string      `json:"teachClassId"`
	HomeworkID                  string      `json:"homeworkId"`
	EndTime                     int64       `json:"endTime"`
	ReadType                    int         `json:"readType"`
	ShowAnswer                  int         `json:"showAnswer"`
	ShowScore                   int         `json:"showScore"`
	Weight                      float64     `json:"weight"`
	SubmitTask                  int         `json:"submitTask"`
	ReviewTask                  int         `json:"reviewTask"`
	Sequence                    float64     `json:"sequence"`
	Creator                     string      `json:"creator"`
	CreatorID                   string      `json:"creatorId"`
	CreateTime                  int64       `json:"createTime"`
	DelaySubmit                 int         `json:"delaySubmit"`             // 1 表示允许补交
	DelaySubmitExtendedTime     int         `json:"delaySubmitExtendedTime"` // 补交延长时长（毫秒），0 表示不限
	MultipleAnswerScoreStrategy int         `json:"multipleAnswerScoreStrategy"`
	OptionDisordered            int         `json:"optionDisordered"`
	QuestionDisordered          int         `json:"questionDisordered"`
	AiReviewStatus              string      `json:"aiReviewStatus"`
	AiReviewStatusTitle         string      `json:"aiReviewStatusTitle"`
	HomeworkDTO                 HomeworkDTO `json:"homeworkDTO"`
	PublishSum                  int         `json:"publishSum"`
}

// HomeworkDTO 对应 homeworkDTO 结构
type HomeworkDTO struct {
	ID                  string        `json:"id"`
	CourseID            string        `json:"courseId"`
	Name                string        `json:"name"`
	TotalScore          float64       `json:"totalScore"`
	OrderNumber         int           `json:"orderNumber"`
	Creator             string        `json:"creator"`
	CreatorID           string        `json:"creatorId"`
	CreateTime          int64         `json:"createTime"`
	IsDelete            int           `json:"isDelete"`
	QuestionCount       int           `json:"questionCount"`
	HomeworkQuestionBOs []interface{} `json:"homeworkQuestionBOs"`
	Status              int           `json:"status"`
	SubStatus           int           `json:"subStatus"` // 0 未提交，1 已提交待批阅，3 已批改
	UserScore           float64       `json:"userScore"`
	ShowAnswer          int           `json:"showAnswer"`
	ShowScore           int           `json:"showScore"`
}

// GetTaskInfo 获取课程作业信息
func GetTaskInfo(
	ctx context.Context,
	client *http.Client,
	basicUrl string,
	token string,
	courseID string,
) (HomeworkListResponse, error) {
	if token == "" {
		return HomeworkListResponse{}, ErrTokenEmpty
	}
	if courseID == "" {
		return HomeworkListResponse{}, ErrCourseIDEmpty
	}

	reqUrl, err := url.JoinPath(basicUrl, "api", "course", "homeworks", "published", "student")
	if err != nil {
		return HomeworkListResponse{}, err
	}
	reqUrl += "?courseId=" + url.QueryEscape(courseID)

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		reqUrl,
		nil,
	)
	if err != nil {
		return HomeworkListResponse{}, err
	}

	req.Header.Set("accept", "application/json, text/plain, */*")
	req.Header.Set("x-access-token", token)
	req.Header.Set("Cookie", "SESSION="+token)
	req.Header.Set("User-Agent", "okhttp/4.12.0")

	resp, err := client.Do(req)
	if err != nil {
		return HomeworkListResponse{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return HomeworkListResponse{}, fmt.Errorf("%w: status=%d", ErrTokenExpired, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return HomeworkListResponse{}, err
	}

	var homeworkListResponse HomeworkListResponse
	if err = json.Unmarshal(body, &homeworkListResponse); err != nil {
		return HomeworkListResponse{}, err
	}
	if !homeworkListResponse.Success || homeworkListResponse.Status != http.StatusOK {
		return HomeworkListResponse{}, fmt.Errorf("查询作业列表失败: %s", homeworkListResponse.Message)
	}

	return homeworkListResponse, nil
}

// HomeworkSubmitResponse 对应交卷接口的响应
type HomeworkSubmitResponse struct {
	Code    int    `json:"code"`
	Success bool   `json:"success"`
	Tracer  string `json:"tracer"`
	Message string `json:"message"`
	Status  int    `json:"status"`
}

// Submithomework 为提交作业函数
func SubmitHomework(
	ctx context.Context,
	client *http.Client,
	basicUrl string,
	token string,
	homeworkPublishID string,
) error {
	if token == "" {
		return ErrTokenEmpty
	}
	if homeworkPublishID == "" {
		return ErrHomeworkPublishIDEmpty
	}

	reqURL, err := url.JoinPath(basicUrl, "api", "course", "hwAnswerSheets")
	if err != nil {
		return err
	}
	reqURL += "?homeworkPublishId=" + url.QueryEscape(homeworkPublishID)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("accept", "application/json, text/plain, */*")
	req.Header.Set("x-access-token", token)
	req.Header.Set("Cookie", "SESSION="+token)
	req.Header.Set("User-Agent", "okhttp/4.12.0")

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	var result HomeworkSubmitResponse
	if err := json.Unmarshal(body, &result); err == nil && result.Code != 0 {
		switch {
		case result.Code == 2000000:
			return nil
		case result.Code == 4010000 || result.Code == 4000203:
			return fmt.Errorf("%w: %s", ErrTokenExpired, result.Message)
		case strings.Contains(result.Message, "已提交") || strings.Contains(result.Message, "撤回"):
			return fmt.Errorf("%w: %s", ErrHomeworkSubmitted, result.Message)
		default:
			return fmt.Errorf("交卷失败: code=%d %s", result.Code, result.Message)
		}
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("交卷失败: status=%d %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return fmt.Errorf("交卷失败: 无法解析响应 %s", strings.TrimSpace(string(body)))
}

// PutAnswer 提交一道题的答案，userAnswer 是已经按平台格式拼好的答案字符串
func PutAnswer(
	ctx context.Context,
	client *http.Client,
	basicUrl string,
	token string,
	questionID string,
	userAnswer string,
) error {
	if token == "" {
		return ErrTokenEmpty
	}
	if questionID == "" {
		return ErrQuestionIDEmpty
	}

	requestBody, err := json.Marshal(map[string]string{
		"homeworkQuestionId": questionID,
		"userAnswer":         userAnswer,
	})
	if err != nil {
		return err
	}

	reqURL, err := url.JoinPath(basicUrl, "api", "course", "hwAnswers", "answer")
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, reqURL, bytes.NewReader(requestBody))
	if err != nil {
		return err
	}
	req.Header.Set("content-type", "application/json;charset=UTF-8")
	req.Header.Set("accept", "application/json, text/plain, */*")
	req.Header.Set("x-access-token", token)
	req.Header.Set("Cookie", "SESSION="+token)
	req.Header.Set("User-Agent", "okhttp/4.12.0")

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: status=%d", ErrTokenExpired, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	var result struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err = json.Unmarshal(body, &result); err != nil {
		return err
	}

	switch result.Code {
	case 2000000:
		return nil
	case 4010000, 4000203:
		return fmt.Errorf("%w: %s", ErrTokenExpired, result.Message)
	default:
		if strings.Contains(result.Message, "已提交") || strings.Contains(result.Message, "撤回") {
			return fmt.Errorf("%w: %s", ErrHomeworkSubmitted, result.Message)
		}
		return fmt.Errorf("提交答案失败: code=%d %s", result.Code, result.Message)
	}
}

// ExperimentReportPageResponse 对应最外层响应结构
type ExperimentReportPageResponse struct {
	Code    int                      `json:"code"`
	Data    ExperimentReportPageData `json:"data"`
	Success bool                     `json:"success"`
	Tracer  string                   `json:"tracer"`
	Message string                   `json:"message"`
	Status  int                      `json:"status"`
}

// ExperimentReportPageData 对应 data 中的分页结构
type ExperimentReportPageData struct {
	Total      int              `json:"total"`
	PageNumber int              `json:"pageNumber"`
	Offset     int              `json:"offset"`
	Limit      int              `json:"limit"`
	PageSize   int              `json:"pageSize"`
	Rows       []ExperimentItem `json:"rows"`
}

// ExperimentItem 对应 rows 中的每一条实验记录
type ExperimentItem struct {
	ID                      string             `json:"id"`
	CourseID                string             `json:"courseId"`
	TeachClassID            string             `json:"teachClassId"`
	TestcaseID              string             `json:"testcaseId"`
	ShowScore               string             `json:"showScore"`
	ShowScoreTitle          string             `json:"showScoreTitle"`
	SubmitTime              int64              `json:"submitTime"`
	ReportRequired          string             `json:"reportRequired"`
	ReportRequiredTitle     string             `json:"reportRequiredTitle"`
	CodeRequired            string             `json:"codeRequired"`
	CodeRequiredTitle       string             `json:"codeRequiredTitle"`
	BeginTime               int64              `json:"beginTime"`
	FinishTime              int64              `json:"finishTime"`
	StudentCount            int                `json:"studentCount"`
	Times                   int                `json:"times"`
	Status                  string             `json:"status"`
	StatusTitle             string             `json:"statusTitle"`
	ShowDownloadManual      string             `json:"showDownloadManual"`
	ShowDownloadManualTitle string             `json:"showDownloadManualTitle"`
	RegulationParams        RegulationParams   `json:"regulationParams"`
	Experiment              Experiment         `json:"experiment"`
	ExperimentReports       []ExperimentReport `json:"experimentReports"`
	HasJudge                bool               `json:"hasJudge"`
	Snap                    bool               `json:"snap"`
	PublishNum              int                `json:"publishNum"`
}

// RegulationParams 对应 regulationParams 结构
type RegulationParams struct {
	IsJudge                       bool    `json:"isJudge"`
	OnlineReport                  string  `json:"onlineReport"`
	NotEarlyEntry                 bool    `json:"notEarlyEntry"`
	ReportScoreRate               float64 `json:"reportScoreRate"`
	ReportUploadType              bool    `json:"reportUploadType"`
	DelayExpPermission            bool    `json:"delayExpPermission"`
	PauseExpPermission            bool    `json:"pauseExpPermission"`
	ReportTemplateType            string  `json:"reportTemplateType"`
	AutomaticSubmission           bool    `json:"automaticSubmission"`
	AiAssistantPermission         bool    `json:"aiAssistantPermission"`
	ExistReportTemplateID         string  `json:"existReportTemplateId"`
	SeeExpStepsPermission         bool    `json:"seeExpStepsPermission"`
	SeeExpResultPermission        bool    `json:"seeExpResultPermission"`
	CopyExpManualPermission       bool    `json:"copyExpManualPermission"`
	ResubmissionsNotAllowed       bool    `json:"resubmissionsNotAllowed"`
	ExistNewReportTemplateID      string  `json:"existNewReportTemplateId"`
	PasteExpReportPermission      bool    `json:"pasteExpReportPermission"`
	SeeExpAnalysisPermission      bool    `json:"seeExpAnalysisPermission"`
	SeeExpSourceCodePermission    bool    `json:"seeExpSourceCodePermission"`
	CopyNormalExpCodePermission   bool    `json:"copyNormalExpCodePermission"`
	SeeExpIntroductionPermission  bool    `json:"seeExpIntroductionPermission"`
	CopyNormalExpManualPermission bool    `json:"copyNormalExpManualPermission"`
}

// Experiment 对应 experiment 结构
type Experiment struct {
	ID            string                 `json:"id"`
	CourseID      string                 `json:"courseId"`
	Name          string                 `json:"name"`
	Type          string                 `json:"type"`
	TypeTitle     string                 `json:"typeTitle"`
	ExperimentID  string                 `json:"experimentId"`
	PeriodMinutes int                    `json:"periodMinutes"`
	Publish       []interface{}          `json:"publish"`
	Resource      ExperimentResource     `json:"resource"`
	Platform      string                 `json:"platform"`
	PlatformTitle string                 `json:"platformTitle"`
	EnvType       string                 `json:"envType"`
	EnvTypeTitle  string                 `json:"envTypeTitle"`
	JsonData      map[string]interface{} `json:"jsonData"`
	CourseWare    string                 `json:"courseWare"`
}

// ExperimentResource 对应 experiment.resource 结构
type ExperimentResource struct {
	NodeSize    int    `json:"nodeSize"`
	UseEip      string `json:"useEip"`
	UseEipTitle string `json:"useEipTitle"`
}

// ExperimentReport 对应 experimentReports 中的单条报告
type ExperimentReport struct {
	ID           string `json:"id"`
	TestcaseID   string `json:"testcaseId"`
	UserID       string `json:"userId"`
	ReportFileID string `json:"reportFileId"`
	SubmitTime   int64  `json:"submitTime"`
	PdfURL       string `json:"pdfUrl"`
	Status       string `json:"status"`
	StatusTitle  string `json:"statusTitle"`
	Reason       string `json:"reason"`
	ReasonTitle  string `json:"reasonTitle"`
}

// GetExperimentInfo 获取课程实验信息
func GetExperimentInfo(
	ctx context.Context,
	client *http.Client,
	basicUrl string,
	token string,
	teachClassID string,
	userID string,
) (ExperimentReportPageResponse, error) {
	if token == "" {
		return ExperimentReportPageResponse{}, ErrTokenEmpty
	}
	if teachClassID == "" {
		return ExperimentReportPageResponse{}, ErrTeachClassIDEmpty
	}
	if userID == "" {
		return ExperimentReportPageResponse{}, ErrUserIDEmpty
	}
	reqUrl, err := url.JoinPath(basicUrl, "api", "course", "teach_classes", teachClassID, "experiments")
	if err != nil {
		return ExperimentReportPageResponse{}, err
	}
	reqUrl += "?userId=" + url.QueryEscape(userID) + "&details=report,experiment,usedTimes,experiment.other"

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		reqUrl,
		nil,
	)
	if err != nil {
		return ExperimentReportPageResponse{}, err
	}

	req.Header.Set("accept", "application/json, text/plain, */*")
	req.Header.Set("x-access-token", token)
	req.Header.Set("Cookie", "SESSION="+token)
	req.Header.Set("User-Agent", "okhttp/4.12.0")

	resp, err := client.Do(req)
	if err != nil {
		return ExperimentReportPageResponse{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ExperimentReportPageResponse{}, fmt.Errorf("%w: status=%d", ErrTokenExpired, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return ExperimentReportPageResponse{}, err
	}

	var experimentReportPageResponse ExperimentReportPageResponse
	if err = json.Unmarshal(body, &experimentReportPageResponse); err != nil {
		return ExperimentReportPageResponse{}, err
	}
	if !experimentReportPageResponse.Success || experimentReportPageResponse.Status != http.StatusOK {
		return ExperimentReportPageResponse{}, fmt.Errorf("查询实验信息失败: %s", experimentReportPageResponse.Message)
	}

	return experimentReportPageResponse, nil
}

// CourseFileListResponse 对应最外层响应结构
type CourseFileListResponse struct {
	Code    int                `json:"code"`
	Data    CourseFileListData `json:"data"`
	Success bool               `json:"success"`
	Tracer  string             `json:"tracer"`
	Message string             `json:"message"`
	Status  int                `json:"status"`
}

// CourseFileListData 对应 data 结构
type CourseFileListData struct {
	SizeSpace   float64             `json:"sizeSpace"`
	MaxSpace    float64             `json:"maxSpace"`
	FieldList   []CourseFile        `json:"fieldList"`
	CatalogInfo []CourseCatalogInfo `json:"catalogInfo"`
}

// CourseFile 对应 fieldList 中的每个文件/文件夹
type CourseFile struct {
	ID             string  `json:"id"`
	RenterType     string  `json:"renterType"`
	RenterID       string  `json:"renterId"`
	Name           string  `json:"name"`
	OriginFileName string  `json:"originFileName"`
	Type           string  `json:"type"`     // 文件夹项可能没有该字段
	FilePath       string  `json:"filePath"` // 文件夹项可能没有该字段
	IsPublic       bool    `json:"isPublic"`
	FileSize       float64 `json:"fileSize"`
	CreateTime     string  `json:"createTime"` // 注意：是字符串，不是时间戳
	CreatorID      string  `json:"creatorId"`
	TotalDowns     int     `json:"totalDowns"`
	Remark         string  `json:"remark"` // 文件夹项可能没有该字段
	IsDelete       int     `json:"isDelete"`
	URL            string  `json:"url"` // 文件夹项可能没有该字段
	PID            string  `json:"pid"`
	IsFolder       bool    `json:"isFolder"`
	VirtualPath    string  `json:"virtualPath"`
	Sort           int     `json:"sort"`
	Public         bool    `json:"public"`
}

// CourseCatalogInfo 对应 catalogInfo 中的目录信息
type CourseCatalogInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	PID  string `json:"pid"` // "0" 是字符串
}

// GetCourseMaterialsInfo 获取课程材料信息
func GetCourseFileInfo(
	ctx context.Context,
	client *http.Client,
	basicUrl string,
	token string,
	courseID string,
) (CourseFileListResponse, error) {
	if token == "" {
		return CourseFileListResponse{}, ErrTokenEmpty
	}
	if courseID == "" {
		return CourseFileListResponse{}, ErrCourseIDEmpty
	}

	reqUrl, err := url.JoinPath(basicUrl, "api", "course", "course_materials", "students")
	if err != nil {
		return CourseFileListResponse{}, err
	}
	reqUrl += "?courseId=" + url.QueryEscape(courseID)

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		reqUrl,
		nil,
	)
	if err != nil {
		return CourseFileListResponse{}, err
	}

	req.Header.Set("accept", "application/json, text/plain, */*")
	req.Header.Set("x-access-token", token)
	req.Header.Set("Cookie", "SESSION="+token)
	req.Header.Set("User-Agent", "okhttp/4.12.0")

	resp, err := client.Do(req)
	if err != nil {
		return CourseFileListResponse{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return CourseFileListResponse{}, fmt.Errorf("%w: status=%d", ErrTokenExpired, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return CourseFileListResponse{}, err
	}

	var courseFileListResponse CourseFileListResponse
	if err = json.Unmarshal(body, &courseFileListResponse); err != nil {
		return CourseFileListResponse{}, err
	}

	return courseFileListResponse, nil
}

// 获取当前TID的所有实验报告数据，reportFileId较为重要
func GetAllExperimentInfo(
	ctx context.Context,
	client *http.Client,
	basicUrl string,
	token string,
	teachClassID string,
) (ExperimentReportPageResponse, error) {
	if token == "" {
		return ExperimentReportPageResponse{}, ErrTokenEmpty
	}
	if teachClassID == "" {
		return ExperimentReportPageResponse{}, ErrTeachClassIDEmpty
	}

	reqUrl, err := url.JoinPath(basicUrl, "api", "course", "teach_classes", teachClassID, "experiments")
	if err != nil {
		return ExperimentReportPageResponse{}, err
	}
	reqUrl += "?details=report,experiment,usedTimes,experiment.other"

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		reqUrl,
		nil,
	)
	if err != nil {
		return ExperimentReportPageResponse{}, err
	}

	req.Header.Set("accept", "application/json, text/plain, */*")
	req.Header.Set("x-access-token", token)
	req.Header.Set("Cookie", "SESSION="+token)
	req.Header.Set("User-Agent", "okhttp/4.12.0")

	resp, err := client.Do(req)
	if err != nil {
		return ExperimentReportPageResponse{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ExperimentReportPageResponse{}, fmt.Errorf("%w: status=%d", ErrTokenExpired, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return ExperimentReportPageResponse{}, err
	}

	var experimentReportPageResponse ExperimentReportPageResponse
	if err = json.Unmarshal(body, &experimentReportPageResponse); err != nil {
		return ExperimentReportPageResponse{}, err
	}
	if !experimentReportPageResponse.Success || experimentReportPageResponse.Status != http.StatusOK {
		return ExperimentReportPageResponse{}, fmt.Errorf("查询实验信息失败: %s", experimentReportPageResponse.Message)
	}

	return experimentReportPageResponse, nil
}

// GetHomeworkQuestions 获取作业题目列表（不含题干和选项）
// HomeworkQuestionListResponse 对应题目列表接口的最外层响应
type HomeworkQuestionListResponse struct {
	Code    int                    `json:"code"`
	Data    []HomeworkQuestionItem `json:"data"`
	Success bool                   `json:"success"`
	Tracer  string                 `json:"tracer"`
	Message string                 `json:"message"`
	Status  int                    `json:"status"`
}

// HomeworkQuestionItem 对应 /api/course/homeworkQuestions/student 的 data 数组元素
// 注意：这个接口只返回题目 ID 和元信息，不含题干和选项
type HomeworkQuestionItem struct {
	ID                        string  `json:"id"` // 就是 questionId
	OrderNumber               int     `json:"orderNumber"`
	QsnType                   int     `json:"qsnType"` // 1单选 2多选 3判断 6填空 7简答 10其他
	EveryScore                float64 `json:"everyScore"`
	IsAnswer                  int     `json:"isAnswer"` // 0未作答 1已作答 5已提交
	TranFer                   bool    `json:"tranFer"`
	ProgramBlankStrategy      string  `json:"programBlankStrategy"`
	ProgramBlankStrategyTitle string  `json:"programBlankStrategyTitle"`
	ProgramScoreStrategy      string  `json:"programScoreStrategy"`
	ProgramScoreStrategyTitle string  `json:"programScoreStrategyTitle"`
}

// GetHomeworkQuestions 按 homeworkId 获取题目 ID 列表（不含题干和选项）
func GetHomeworkQuestions(
	ctx context.Context,
	client *http.Client,
	basicUrl string,
	token string,
	homeworkID string,
) (HomeworkQuestionListResponse, error) {
	if token == "" {
		return HomeworkQuestionListResponse{}, ErrTokenEmpty
	}
	if homeworkID == "" {
		return HomeworkQuestionListResponse{}, ErrHomeworkIDEmpty
	}

	reqUrl, err := url.JoinPath(basicUrl, "api", "course", "homeworkQuestions", "student")
	if err != nil {
		return HomeworkQuestionListResponse{}, err
	}
	reqUrl += "?homeworkId=" + url.QueryEscape(homeworkID)

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		reqUrl,
		nil,
	)
	if err != nil {
		return HomeworkQuestionListResponse{}, err
	}

	req.Header.Set("accept", "application/json, text/plain, */*")
	req.Header.Set("x-access-token", token)
	req.Header.Set("Cookie", "SESSION="+token)
	req.Header.Set("User-Agent", "okhttp/4.12.0")

	resp, err := client.Do(req)
	if err != nil {
		return HomeworkQuestionListResponse{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return HomeworkQuestionListResponse{}, fmt.Errorf("%w: status=%d", ErrTokenExpired, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return HomeworkQuestionListResponse{}, err
	}

	var homeworkQuestionListResponse HomeworkQuestionListResponse
	if err = json.Unmarshal(body, &homeworkQuestionListResponse); err != nil {
		return HomeworkQuestionListResponse{}, err
	}
	if !homeworkQuestionListResponse.Success || homeworkQuestionListResponse.Status != http.StatusOK {
		return HomeworkQuestionListResponse{}, fmt.Errorf("查询作业题目失败: %s", homeworkQuestionListResponse.Message)
	}

	return homeworkQuestionListResponse, nil
}

// QuestionDetailResponse 单题详情响应，Data 延迟到确定题型后再解析
type QuestionDetailResponse struct {
	Code    int             `json:"code"`
	Data    json.RawMessage `json:"data"`
	Success bool            `json:"success"`
	Tracer  string          `json:"tracer"`
	Message string          `json:"message"`
	Status  int             `json:"status"`
}

// Option 对应选择题的选项信息
type Option struct {
	ID      string `json:"id"`
	Content string `json:"optionContent"`
}

// Attachment 对应简答题的附件信息
type Attachment struct {
	ID             string  `json:"id"`
	OriginFileName string  `json:"originFileName"`
	URL            string  `json:"url"`
	FileSize       float64 `json:"fileSize"`
	Type           string  `json:"type"`
	CreateTime     string  `json:"createTime"`
}

// 单选题 qsnType=1
type SingleChoiceQuestion struct {
	QsnType     int      `json:"qsnType"`
	ID          string   `json:"id"`
	HomeworkID  string   `json:"homeworkId"`
	OrderNumber int      `json:"orderNumber"`
	TitleText   string   `json:"titleText"`
	EveryScore  float64  `json:"everyScore"`
	Difficulty  int      `json:"difficulty"`
	IsAutojudge int      `json:"isAutojudge"`
	Options     []Option `json:"options"`
	Answer      *string  `json:"answer"`
	Tip         *string  `json:"tip"`
	UserAnswer  *string  `json:"userAnswer"`
	UserScore   *float64 `json:"userScore"`
	IsCorrect   *int     `json:"isCorrect"`
	Knowledges  string   `json:"knowledges"`
	Labels      string   `json:"labels"`
}

// 多选题 qsnType=2
type MultiChoiceQuestion struct {
	QsnType     int      `json:"qsnType"`
	ID          string   `json:"id"`
	HomeworkID  string   `json:"homeworkId"`
	OrderNumber int      `json:"orderNumber"`
	TitleText   string   `json:"titleText"`
	EveryScore  float64  `json:"everyScore"`
	Difficulty  int      `json:"difficulty"`
	IsAutojudge int      `json:"isAutojudge"`
	Options     []Option `json:"options"`
	Answer      *string  `json:"answer"`
	Tip         *string  `json:"tip"`
	UserAnswer  *string  `json:"userAnswer"`
	UserScore   *float64 `json:"userScore"`
	IsCorrect   *int     `json:"isCorrect"`
	Knowledges  string   `json:"knowledges"`
	Labels      string   `json:"labels"`
}

// 判断题 qsnType=3
type TrueFalseQuestion struct {
	QsnType     int      `json:"qsnType"`
	ID          string   `json:"id"`
	HomeworkID  string   `json:"homeworkId"`
	OrderNumber int      `json:"orderNumber"`
	TitleText   string   `json:"titleText"`
	EveryScore  float64  `json:"everyScore"`
	Difficulty  int      `json:"difficulty"`
	IsAutojudge int      `json:"isAutojudge"`
	Answer      *string  `json:"answer"`
	Tip         *string  `json:"tip"`
	UserAnswer  *string  `json:"userAnswer"`
	UserScore   *float64 `json:"userScore"`
	IsCorrect   *int     `json:"isCorrect"`
	Knowledges  string   `json:"knowledges"`
	Labels      string   `json:"labels"`
}

// 填空题 qsnType=6
type FillBlankQuestion struct {
	QsnType         int      `json:"qsnType"`
	ID              string   `json:"id"`
	HomeworkID      string   `json:"homeworkId"`
	OrderNumber     int      `json:"orderNumber"`
	TitleText       string   `json:"titleText"`
	EveryScore      float64  `json:"everyScore"`
	Difficulty      int      `json:"difficulty"`
	IsAutojudge     int      `json:"isAutojudge"`
	Answer          *string  `json:"answer"`
	Tip             *string  `json:"tip"`
	UserAnswer      *string  `json:"userAnswer"`
	UserScore       *float64 `json:"userScore"`
	IsCorrect       *int     `json:"isCorrect"`
	TiankongCount   int      `json:"tiankongCount"`
	FillBlankResult []bool   `json:"fillBlankResult"`
	IsCase          int      `json:"isCase"`
	IsOrder         int      `json:"isOrder"`
	Knowledges      string   `json:"knowledges"`
	Labels          string   `json:"labels"`
}

// 简答题 qsnType=7
type ShortAnswerQuestion struct {
	QsnType        int         `json:"qsnType"`
	ID             string      `json:"id"`
	HomeworkID     string      `json:"homeworkId"`
	OrderNumber    int         `json:"orderNumber"`
	TitleText      string      `json:"titleText"`
	EveryScore     float64     `json:"everyScore"`
	Difficulty     int         `json:"difficulty"`
	IsAutojudge    int         `json:"isAutojudge"`
	Answer         *string     `json:"answer"`
	Tip            *string     `json:"tip"`
	UserAnswer     *string     `json:"userAnswer"`
	UserScore      *float64    `json:"userScore"`
	IsCorrect      *int        `json:"isCorrect"`
	AttachmentType int         `json:"attachmentType"`
	AttachmentStu  *Attachment `json:"attachmentStu"`
	Knowledges     string      `json:"knowledges"`
	Labels         string      `json:"labels"`
}

// GetQuestionDetail 按 questionId 读题，qsnType 决定返回哪种题型结构体
func GetQuestionDetail(
	ctx context.Context,
	client *http.Client,
	basicUrl string,
	token string,
	qsnType int,
	questionID string,
) (any, error) {
	if token == "" {
		return nil, ErrTokenEmpty
	}
	if questionID == "" {
		return nil, ErrQuestionIDEmpty
	}

	reqUrl, err := url.JoinPath(
		basicUrl,
		"api", "course", "homeworkQuestions", questionID, "student", "detail",
	)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		reqUrl,
		nil,
	)
	if err != nil {
		return nil, err
	}

	req.Header.Set("accept", "application/json, text/plain, */*")
	req.Header.Set("x-access-token", token)
	req.Header.Set("Cookie", "SESSION="+token)
	req.Header.Set("User-Agent", "okhttp/4.12.0")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status=%d", ErrTokenExpired, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var questionDetailResponse QuestionDetailResponse
	if err = json.Unmarshal(body, &questionDetailResponse); err != nil {
		return nil, err
	}
	if !questionDetailResponse.Success || questionDetailResponse.Status != http.StatusOK {
		return nil, fmt.Errorf("查询题目详情失败: %s", questionDetailResponse.Message)
	}
	if len(questionDetailResponse.Data) == 0 || string(questionDetailResponse.Data) == "null" {
		return nil, fmt.Errorf("题目 %s 详情为空", questionID)
	}

	switch qsnType {
	case 1:
		var singleChoiceQuestion SingleChoiceQuestion
		if err = json.Unmarshal(questionDetailResponse.Data, &singleChoiceQuestion); err != nil {
			return nil, err
		}
		return singleChoiceQuestion, nil

	case 2:
		var multiChoiceQuestion MultiChoiceQuestion
		if err = json.Unmarshal(questionDetailResponse.Data, &multiChoiceQuestion); err != nil {
			return nil, err
		}
		return multiChoiceQuestion, nil

	case 3:
		var trueFalseQuestion TrueFalseQuestion
		if err = json.Unmarshal(questionDetailResponse.Data, &trueFalseQuestion); err != nil {
			return nil, err
		}
		return trueFalseQuestion, nil

	case 6:
		var fillBlankQuestion FillBlankQuestion
		if err = json.Unmarshal(questionDetailResponse.Data, &fillBlankQuestion); err != nil {
			return nil, err
		}
		return fillBlankQuestion, nil

	case 7:
		var shortAnswerQuestion ShortAnswerQuestion
		if err = json.Unmarshal(questionDetailResponse.Data, &shortAnswerQuestion); err != nil {
			return nil, err
		}
		return shortAnswerQuestion, nil
	}

	return nil, ErrUnsupportedQsnType
}

type ExperimentReportResponse struct {
	Code    int    `json:"code"`
	Data    string `json:"data"`
	Success bool   `json:"success"`
	Message string `json:"message"`
	Status  int    `json:"status"`
}

// DownloadExperimentReport 下载实验报告文件并写入 path，返回写入字节数
//
// 注意：path 必须是完整的文件路径，包括文件名和扩展名，例如 "/path/to/report.pdf"
func DownloadExperimentReport(
	ctx context.Context,
	client *http.Client,
	basicUrl string,
	token string,
	fileID string,
	path string,
) (int64, error) {
	if token == "" {
		return 0, ErrTokenEmpty
	}
	if fileID == "" {
		return 0, ErrFileIDEmpty
	}

	reqUrl, err := url.JoinPath(basicUrl, "api", "attachment", "attachments", fileID, "download", "new")
	if err != nil {
		return 0, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqUrl, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("accept", "application/json, text/plain, */*")
	req.Header.Set("x-access-token", token)

	jsonResp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer jsonResp.Body.Close()

	body, err := io.ReadAll(jsonResp.Body)
	if err != nil {
		return 0, err
	}

	var experimentReportResponse ExperimentReportResponse
	if err = json.Unmarshal(body, &experimentReportResponse); err != nil {
		return 0, err
	}

	if experimentReportResponse.Code != 2000000 {
		return 0, fmt.Errorf("failed to get download URL: code=%d, message=%s",
			experimentReportResponse.Code, experimentReportResponse.Message)
	}

	downloadURL := experimentReportResponse.Data
	if downloadURL == "" {
		return 0, errors.New("download URL is empty")
	}

	fileReq, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return 0, err
	}

	fileResp, err := client.Do(fileReq)
	if err != nil {
		return 0, err
	}
	defer fileResp.Body.Close()

	if fileResp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("failed to download file: status=%d", fileResp.StatusCode)
	}

	file, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	defer file.Close()

	written, err := io.Copy(file, fileResp.Body)
	if err != nil {
		return written, err
	}

	return written, nil
}

// ClassmateListResponse 对应同学列表接口的最外层响应结构
type ClassmateListResponse struct {
	Code    int               `json:"code"`
	Data    ClassmateListData `json:"data"`
	Success bool              `json:"success"`
	Tracer  string            `json:"tracer"`
	Message string            `json:"message"`
	Status  int               `json:"status"`
}

// ClassmateListData 对应 data 中的分页结构
type ClassmateListData struct {
	Total      int             `json:"total"`
	PageNumber int             `json:"pageNumber"`
	Offset     int             `json:"offset"`
	Limit      int             `json:"limit"`
	PageSize   int             `json:"pageSize"`
	Rows       []ClassmateItem `json:"rows"`
}

// ClassmateItem 对应 rows 中的每一条同学记录
type ClassmateItem struct {
	ID           string        `json:"id"`
	Mid          string        `json:"mid"`
	UserID       string        `json:"userid"` // 同学 uid
	CourseID     string        `json:"courseId"`
	TeachClassID string        `json:"teachClassId"`
	Archived     bool          `json:"archived"`
	Grouped      bool          `json:"grouped"`
	Focus        bool          `json:"focus"`
	User         ClassmateUser `json:"user"`
}

// ClassmateUser 对应 user 中的同学信息
type ClassmateUser struct {
	Mid           string `json:"mid"`
	UserID        string `json:"userid"` // 同学 uid
	Code          string `json:"code"`   // 学号
	Name          string `json:"name"`   // 同学姓名
	SchoolID      string `json:"schoolId"`
	SchoolName    string `json:"schoolName"`
	CollegeID     string `json:"collegeId"`
	CollegeName   string `json:"collegeName"`
	MajorID       string `json:"majorId"`
	MajorName     string `json:"majorName"`
	ClassradeID   string `json:"classradeId"`
	ClassradeName string `json:"classradeName"`
}

// GetClassmateList 获取整个教学班的同学列表
func GetClassmateList(
	ctx context.Context,
	client *http.Client,
	basicUrl string,
	token string,
	courseID string,
	teachClassID string,
) (ClassmateListResponse, error) {
	if token == "" {
		return ClassmateListResponse{}, ErrTokenEmpty
	}
	if courseID == "" {
		return ClassmateListResponse{}, ErrCourseIDEmpty
	}
	if teachClassID == "" {
		return ClassmateListResponse{}, ErrTeachClassIDEmpty
	}

	reqUrl, err := url.JoinPath(basicUrl, "api", "course", "courses", courseID, "students", "v1")
	if err != nil {
		return ClassmateListResponse{}, err
	}

	const pageSize = 100
	var classmateListResponse ClassmateListResponse
	for pageNumber := 1; ; pageNumber++ {
		pageReqUrl := fmt.Sprintf("%s?teachClassId=%s&pageNumber=%d&pageSize=%d", reqUrl, url.QueryEscape(teachClassID), pageNumber, pageSize)

		req, err := http.NewRequestWithContext(
			ctx,
			http.MethodGet,
			pageReqUrl,
			nil,
		)
		if err != nil {
			return ClassmateListResponse{}, err
		}

		req.Header.Set("accept", "application/json, text/plain, */*")
		req.Header.Set("x-access-token", token)
		req.Header.Set("Cookie", "SESSION="+token)
		req.Header.Set("User-Agent", "okhttp/4.12.0")

		resp, err := client.Do(req)
		if err != nil {
			return ClassmateListResponse{}, err
		}

		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return ClassmateListResponse{}, fmt.Errorf("%w: status=%d", ErrTokenExpired, resp.StatusCode)
		}

		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return ClassmateListResponse{}, err
		}

		var pageResponse ClassmateListResponse
		if err = json.Unmarshal(body, &pageResponse); err != nil {
			return ClassmateListResponse{}, err
		}
		if !pageResponse.Success || pageResponse.Status != http.StatusOK {
			return ClassmateListResponse{}, fmt.Errorf("查询同学列表失败: %s", pageResponse.Message)
		}

		if pageNumber == 1 {
			classmateListResponse = pageResponse
		} else {
			classmateListResponse.Data.Rows = append(classmateListResponse.Data.Rows, pageResponse.Data.Rows...)
		}

		if len(classmateListResponse.Data.Rows) >= pageResponse.Data.Total || len(pageResponse.Data.Rows) == 0 {
			return classmateListResponse, nil
		}
	}
}

// MaxExperimentReportFileSize 是实验报告文件的最大大小。
const MaxExperimentReportFileSize = 20 * 1024 * 1024

// experimentReportConvertInterval 是查询实验报告格式转换状态的间隔，测试时可调整。
var experimentReportConvertInterval = time.Second

// ExperimentReportUploadInfo 对应实验报告上传地址接口 data 中的信息
type ExperimentReportUploadInfo struct {
	SignedURL                  string            `json:"signedUrl"`
	ActualSignedRequestHeaders map[string]string `json:"actualSignedRequestHeaders"`
	FileURL                    string            `json:"fileUrl"`
	ObjectKey                  string            `json:"objectKey"`
	SysName                    string            `json:"sysName"`
}

// ExperimentReportUploadResponse 对应实验报告上传地址接口的最外层响应结构
type ExperimentReportUploadResponse struct {
	Code    int                        `json:"code"`
	Data    ExperimentReportUploadInfo `json:"data"`
	Success bool                       `json:"success"`
	Tracer  string                     `json:"tracer"`
	Message string                     `json:"message"`
	Status  int                        `json:"status"`
}

// ExperimentReportUpload 是上传实验报告后得到的、保存报告信息所需的数据
type ExperimentReportUpload struct {
	ObjectKey      string
	OriginFileName string
	Name           string
	FileSize       int64
}

// ExperimentReportSaveResponse 对应保存实验报告信息接口的响应
type ExperimentReportSaveResponse struct {
	Code    int    `json:"code"`
	Success bool   `json:"success"`
	Tracer  string `json:"tracer"`
	Message string `json:"message"`
	Status  int    `json:"status"`
}

// ExperimentReportSubmitResponse 对应提交实验报告接口的响应
type ExperimentReportSubmitResponse struct {
	Code    int    `json:"code"`
	Success bool   `json:"success"`
	Tracer  string `json:"tracer"`
	Message string `json:"message"`
	Status  int    `json:"status"`
}

// ExperimentReportConvertStatusResponse 对应查询实验报告格式转换状态接口的响应
type ExperimentReportConvertStatusResponse struct {
	Code    int    `json:"code"`
	Data    string `json:"data"`
	Success bool   `json:"success"`
	Tracer  string `json:"tracer"`
	Message string `json:"message"`
	Status  int    `json:"status"`
}

// UploadExperimentReport 上传实验报告文件，返回保存报告信息所需的字段。
// 仅支持 docx、pdf 文件，文件大小不能超过 20MB。
func UploadExperimentReport(
	ctx context.Context,
	client *http.Client,
	basicUrl string,
	token string,
	courseID string,
	filePath string,
) (ExperimentReportUpload, error) {
	if token == "" {
		return ExperimentReportUpload{}, ErrTokenEmpty
	}
	if courseID == "" {
		return ExperimentReportUpload{}, ErrCourseIDEmpty
	}
	if filePath == "" {
		return ExperimentReportUpload{}, fmt.Errorf("实验报告文件路径为空")
	}

	ext := strings.ToLower(filepath.Ext(filePath))
	if ext != ".docx" && ext != ".pdf" {
		return ExperimentReportUpload{}, fmt.Errorf("实验报告仅支持 docx 或 pdf 文件")
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		return ExperimentReportUpload{}, err
	}
	if len(data) == 0 {
		return ExperimentReportUpload{}, ErrExperimentFileEmpty
	}
	if len(data) > MaxExperimentReportFileSize {
		return ExperimentReportUpload{}, fmt.Errorf("实验报告文件不能超过20MB")
	}

	return uploadExperimentReport(ctx, client, basicUrl, token, courseID, filepath.Base(filePath), data)
}

// UploadExperimentReportData 上传内存中的实验报告，返回保存报告信息所需的字段。
// 仅支持 docx、pdf 文件，文件大小不能超过 20MB。
func UploadExperimentReportData(
	ctx context.Context,
	client *http.Client,
	basicUrl string,
	token string,
	courseID string,
	fileName string,
	data []byte,
) (ExperimentReportUpload, error) {
	if token == "" {
		return ExperimentReportUpload{}, ErrTokenEmpty
	}
	if courseID == "" {
		return ExperimentReportUpload{}, ErrCourseIDEmpty
	}

	fileName = reportBaseName(fileName)
	if fileName == "" {
		return ExperimentReportUpload{}, fmt.Errorf("实验报告文件名为空")
	}
	ext := strings.ToLower(filepath.Ext(fileName))
	if ext != ".docx" && ext != ".pdf" {
		return ExperimentReportUpload{}, fmt.Errorf("实验报告仅支持 docx 或 pdf 文件")
	}
	if len(data) == 0 {
		return ExperimentReportUpload{}, ErrExperimentFileEmpty
	}
	if len(data) > MaxExperimentReportFileSize {
		return ExperimentReportUpload{}, fmt.Errorf("实验报告文件不能超过20MB")
	}

	return uploadExperimentReport(ctx, client, basicUrl, token, courseID, fileName, data)
}

func reportBaseName(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		return name[i+1:]
	}
	return name
}

func uploadExperimentReport(
	ctx context.Context,
	client *http.Client,
	basicUrl string,
	token string,
	courseID string,
	fileName string,
	data []byte,
) (ExperimentReportUpload, error) {
	reqURL, err := url.JoinPath(basicUrl, "api", "attachment", "obsHw", "obsUploadFile")
	if err != nil {
		return ExperimentReportUpload{}, err
	}
	query := url.Values{}
	query.Set("fileName", fileName)
	query.Set("renterType", "attachment")
	query.Set("renterId", courseID)
	reqURL += "?" + query.Encode()

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		reqURL,
		nil,
	)
	if err != nil {
		return ExperimentReportUpload{}, err
	}

	req.Header.Set("accept", "application/json, text/plain, */*")
	req.Header.Set("x-access-token", token)
	req.Header.Set("Cookie", "SESSION="+token)
	req.Header.Set("User-Agent", "okhttp/4.12.0")

	resp, err := client.Do(req)
	if err != nil {
		return ExperimentReportUpload{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ExperimentReportUpload{}, fmt.Errorf("%w: status=%d", ErrTokenExpired, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return ExperimentReportUpload{}, err
	}

	var uploadResponse ExperimentReportUploadResponse
	if err = json.Unmarshal(body, &uploadResponse); err != nil {
		return ExperimentReportUpload{}, err
	}
	if uploadResponse.Code != 2000000 && (!uploadResponse.Success || uploadResponse.Status != http.StatusOK) {
		return ExperimentReportUpload{}, fmt.Errorf("获取实验报告上传地址失败: %s", uploadResponse.Message)
	}
	if uploadResponse.Data.SignedURL == "" {
		return ExperimentReportUpload{}, fmt.Errorf("获取实验报告上传地址失败: signedUrl 为空")
	}

	uploadReq, err := http.NewRequestWithContext(
		ctx,
		http.MethodPut,
		uploadResponse.Data.SignedURL,
		bytes.NewReader(data),
	)
	if err != nil {
		return ExperimentReportUpload{}, err
	}
	for key, value := range uploadResponse.Data.ActualSignedRequestHeaders {
		uploadReq.Header.Set(key, value)
	}

	uploadResp, err := client.Do(uploadReq)
	if err != nil {
		return ExperimentReportUpload{}, err
	}
	defer uploadResp.Body.Close()

	if uploadResp.StatusCode < http.StatusOK || uploadResp.StatusCode >= http.StatusMultipleChoices {
		uploadBody, _ := io.ReadAll(uploadResp.Body)
		return ExperimentReportUpload{}, fmt.Errorf("上传实验报告失败: status=%d %s", uploadResp.StatusCode, strings.TrimSpace(string(uploadBody)))
	}

	return ExperimentReportUpload{
		ObjectKey:      uploadResponse.Data.ObjectKey,
		OriginFileName: fileName,
		Name:           uploadResponse.Data.SysName,
		FileSize:       int64(len(data)),
	}, nil
}

// SaveExperimentReport 保存上传后的实验报告信息
func SaveExperimentReport(
	ctx context.Context,
	client *http.Client,
	basicUrl string,
	token string,
	testcaseID string,
	upload ExperimentReportUpload,
) error {
	if token == "" {
		return ErrTokenEmpty
	}
	if testcaseID == "" {
		return fmt.Errorf("testcaseId 为空")
	}
	if upload.ObjectKey == "" {
		return fmt.Errorf("objectKey 为空")
	}
	if upload.OriginFileName == "" {
		return fmt.Errorf("实验报告文件名为空")
	}

	requestBody, err := json.Marshal(struct {
		ObjectKey      string `json:"objectKey"`
		OriginFileName string `json:"originFileName"`
		Name           string `json:"name"`
		FileSize       int64  `json:"fileSize"`
		TestcaseID     string `json:"testcaseId"`
	}{
		ObjectKey:      upload.ObjectKey,
		OriginFileName: upload.OriginFileName,
		Name:           upload.Name,
		FileSize:       upload.FileSize,
		TestcaseID:     testcaseID,
	})
	if err != nil {
		return err
	}

	reqURL, err := url.JoinPath(basicUrl, "api", "course", "testcaseReports", "saveTestcaseReports")
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		reqURL,
		bytes.NewReader(requestBody),
	)
	if err != nil {
		return err
	}
	req.Header.Set("content-type", "application/json;charset=UTF-8")
	req.Header.Set("accept", "application/json, text/plain, */*")
	req.Header.Set("x-access-token", token)
	req.Header.Set("Cookie", "SESSION="+token)
	req.Header.Set("User-Agent", "okhttp/4.12.0")

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	var result ExperimentReportSaveResponse
	if err = json.Unmarshal(body, &result); err != nil {
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("保存实验报告信息失败: status=%d %s", resp.StatusCode, strings.TrimSpace(string(body)))
		}
		return err
	}
	if result.Code == 2000000 || (result.Success && result.Status == http.StatusOK) {
		return nil
	}
	switch result.Code {
	case 4010000, 4000203:
		return fmt.Errorf("%w: %s", ErrTokenExpired, result.Message)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("保存实验报告信息失败: status=%d %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return fmt.Errorf("保存实验报告信息失败: code=%d %s", result.Code, result.Message)
}

// GetExperimentReportConvertStatus 查询实验报告格式转换状态，返回 waiting、success 或 failed
func GetExperimentReportConvertStatus(
	ctx context.Context,
	client *http.Client,
	basicUrl string,
	token string,
	testcaseID string,
) (string, error) {
	if token == "" {
		return "", ErrTokenEmpty
	}
	if testcaseID == "" {
		return "", fmt.Errorf("testcaseId 为空")
	}

	reqURL, err := url.JoinPath(basicUrl, "api", "course", "testcaseReports", "queryConvertStatus")
	if err != nil {
		return "", err
	}
	reqURL += "?testcaseId=" + url.QueryEscape(testcaseID)

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		reqURL,
		nil,
	)
	if err != nil {
		return "", err
	}
	req.Header.Set("accept", "application/json, text/plain, */*")
	req.Header.Set("x-access-token", token)
	req.Header.Set("Cookie", "SESSION="+token)
	req.Header.Set("User-Agent", "okhttp/4.12.0")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%w: status=%d", ErrTokenExpired, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	var result ExperimentReportConvertStatusResponse
	if err = json.Unmarshal(body, &result); err != nil {
		return "", err
	}
	if !result.Success || result.Status != http.StatusOK {
		return "", fmt.Errorf("查询实验报告格式转换状态失败: %s", result.Message)
	}
	return result.Data, nil
}

// SubmitExperimentReport 提交实验报告，对应最终提交接口。
// 调用前需要先上传报告并保存报告信息（可参考 SubmitExperimentReportFile）。
func SubmitExperimentReport(
	ctx context.Context,
	client *http.Client,
	basicUrl string,
	token string,
	testcaseID string,
	teachClassID string,
) error {
	if token == "" {
		return ErrTokenEmpty
	}
	if testcaseID == "" {
		return fmt.Errorf("testcaseId 为空")
	}
	if teachClassID == "" {
		return ErrTeachClassIDEmpty
	}

	reqURL, err := url.JoinPath(basicUrl, "api", "course", "courseTestcases", testcaseID, "commitCourseTestcase")
	if err != nil {
		return err
	}
	reqURL += "?id=" + url.QueryEscape(testcaseID) + "&teachClassId=" + url.QueryEscape(teachClassID)

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPut,
		reqURL,
		nil,
	)
	if err != nil {
		return err
	}
	req.Header.Set("accept", "application/json, text/plain, */*")
	req.Header.Set("x-access-token", token)
	req.Header.Set("Cookie", "SESSION="+token)
	req.Header.Set("User-Agent", "okhttp/4.12.0")

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	var result ExperimentReportSubmitResponse
	if err = json.Unmarshal(body, &result); err != nil {
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("提交实验报告失败: status=%d %s", resp.StatusCode, strings.TrimSpace(string(body)))
		}
		return err
	}
	if result.Code == 2000000 || (result.Success && result.Status == http.StatusOK) {
		return nil
	}
	switch result.Code {
	case 4010000, 4000203:
		return fmt.Errorf("%w: %s", ErrTokenExpired, result.Message)
	}
	if strings.Contains(result.Message, "已提交") || strings.Contains(result.Message, "撤回") {
		return fmt.Errorf("实验报告已提交: %s", result.Message)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("提交实验报告失败: status=%d %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return fmt.Errorf("提交实验报告失败: code=%d %s", result.Code, result.Message)
}

// SubmitExperimentReportFile 按平台网页的流程完整提交一份实验报告：
// 上传文件、保存报告信息、等待 docx 转换成功，最后调用提交接口。
func SubmitExperimentReportFile(
	ctx context.Context,
	client *http.Client,
	basicUrl string,
	token string,
	courseID string,
	teachClassID string,
	testcaseID string,
	filePath string,
) error {
	upload, err := UploadExperimentReport(ctx, client, basicUrl, token, courseID, filePath)
	if err != nil {
		return err
	}
	return finishExperimentReportSubmission(ctx, client, basicUrl, token, teachClassID, testcaseID, filepath.Ext(filePath), upload)
}

// SubmitExperimentReportData 与 SubmitExperimentReportFile 流程相同，但直接从内存读取报告内容。
func SubmitExperimentReportData(
	ctx context.Context,
	client *http.Client,
	basicUrl string,
	token string,
	courseID string,
	teachClassID string,
	testcaseID string,
	fileName string,
	data []byte,
) error {
	upload, err := UploadExperimentReportData(ctx, client, basicUrl, token, courseID, fileName, data)
	if err != nil {
		return err
	}
	return finishExperimentReportSubmission(ctx, client, basicUrl, token, teachClassID, testcaseID, filepath.Ext(reportBaseName(fileName)), upload)
}

func finishExperimentReportSubmission(
	ctx context.Context,
	client *http.Client,
	basicUrl string,
	token string,
	teachClassID string,
	testcaseID string,
	ext string,
	upload ExperimentReportUpload,
) error {
	if err := SaveExperimentReport(ctx, client, basicUrl, token, testcaseID, upload); err != nil {
		return err
	}

	if strings.EqualFold(ext, ".docx") {
		for {
			status, err := GetExperimentReportConvertStatus(ctx, client, basicUrl, token, testcaseID)
			if err != nil {
				return err
			}
			if status == "success" {
				break
			}
			if status == "failed" {
				return fmt.Errorf("实验报告格式转换失败")
			}

			timer := time.NewTimer(experimentReportConvertInterval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
	}

	return SubmitExperimentReport(ctx, client, basicUrl, token, testcaseID, teachClassID)
}
