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

const defaultHomeworkInterval = 30 * time.Second

// HomeworkState 是自动作业过程中返回的状态
type HomeworkState struct {
	Status  string
	Pending int
	Courses []CourseState
}

// CourseState 是一门课程的作业情况快照
type CourseState struct {
	Name          string
	HasHomework   bool
	Pending       int
	PendingSubmit int
	Submitted     int
	Skipped       int
	Expired       int
	Error         string
	Warning       string
}

// AutoHomework 在内部循环检查作业，自动作答未作答的题目并交卷，完成后等待 interval 再检查下一轮。
// channel 由调用方创建并维护，本函数只负责写入状态，不会关闭 channel；
// token 过期等错误会直接返回并退出，由调用方更新 token 后重新启动
func (h *HomeworkService) AutoHomework(ctx context.Context, token string, aiToken string, interval time.Duration, states chan<- HomeworkState) error {
	if token == "" {
		return course.ErrTokenEmpty
	}
	if interval <= 0 {
		interval = defaultHomeworkInterval
	}
	send := func(state HomeworkState) bool {
		select {
		case states <- state:
			return true
		case <-ctx.Done():
			return false
		}
	}
	// 本账号本次运行中已确认无法完成的作业，后续轮询不再尝试，避免重复调用 AI。
	skipped := make(map[string]struct{})
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := h.checkOnce(ctx, token, aiToken, skipped, send); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if isTokenInvalid(err) {
				return err
			}
			h.logger.Error("自动作业失败", "error", err)
			if !send(HomeworkState{Status: "自动作业失败: " + err.Error()}) {
				return ctx.Err()
			}
		}
		if err := sleepWithContext(ctx, interval); err != nil {
			return err
		}
	}
}

// CheckHomework 执行一轮作业检查与提交并返回最终状态，不循环等待
func (h *HomeworkService) CheckHomework(ctx context.Context, token string, aiToken string) (HomeworkState, error) {
	return h.checkOnce(ctx, token, aiToken, make(map[string]struct{}), func(HomeworkState) bool { return true })
}

// checkOnce 扫描全部课程作业并处理可提交的作业
func (h *HomeworkService) checkOnce(ctx context.Context, token string, aiToken string, skipped map[string]struct{}, emit func(HomeworkState) bool) (HomeworkState, error) {
	if !emit(HomeworkState{Status: "正在检查作业"}) {
		return HomeworkState{}, ctx.Err()
	}

	response, err := course.GetCourseInfo(ctx, h.client, h.basicUrl, token)
	if err != nil {
		return HomeworkState{}, err
	}
	if len(response.Data) == 0 {
		state := HomeworkState{Status: "暂无课程", Courses: []CourseState{}}
		if !emit(state) {
			return HomeworkState{}, ctx.Err()
		}
		return state, nil
	}

	needInfos := make([]course.NeedInfo, 0, len(response.Data))
	for _, c := range response.Data {
		if c.ID == "" {
			state := HomeworkState{Status: "暂无课程", Courses: []CourseState{}}
			if !emit(state) {
				return HomeworkState{}, ctx.Err()
			}
			return state, nil
		}
		needInfo := course.NeedInfo{CourseName: c.Name, CourseID: c.ID}
		if len(c.TeachClasses) > 0 {
			needInfo.TeachClassID = c.TeachClasses[0].ID
		}
		needInfos = append(needInfos, needInfo)
	}

	scan, scanErr := h.scanCourses(ctx, token, needInfos, skipped)
	snapshot := HomeworkState{Courses: scan.courses}
	if !emit(snapshot) {
		return HomeworkState{}, ctx.Err()
	}
	if scanErr != nil {
		return snapshot, scanErr
	}

	blockedSuffix := ""
	if scan.blocked > 0 {
		blockedSuffix = fmt.Sprintf("，另 %d 个已截止作业无法提交", scan.blocked)
	}
	if len(scan.pending) == 0 {
		status := "暂无待作答作业" + blockedSuffix
		if scan.skipped > 0 {
			status += fmt.Sprintf("，另 %d 个作业已跳过", scan.skipped)
		}
		state := HomeworkState{Status: status, Courses: scan.courses}
		if !emit(state) {
			return HomeworkState{}, ctx.Err()
		}
		return state, nil
	}

	submittedQuestions := 0
	submittedHomeworks := 0
	skippedSubmitted := 0
	skippedQuestions := 0
	noAI := 0
	for _, item := range scan.pending {
		if err := ctx.Err(); err != nil {
			return HomeworkState{Courses: scan.courses}, err
		}
		if item.unanswered > 0 && aiToken == "" {
			noAI += item.unanswered
			continue
		}
		remaining := scan.unanswered - submittedQuestions - skippedQuestions
		var status string
		if item.unanswered == 0 {
			status = "正在交卷"
		} else {
			status = fmt.Sprintf("正在作答：剩余 %d 题", remaining)
		}
		if !emit(HomeworkState{Status: status, Pending: remaining, Courses: scan.courses}) {
			return HomeworkState{}, ctx.Err()
		}
		if err := h.FinishHomework(ctx, token, aiToken, item.task, item.questions); err != nil {
			if errors.Is(err, course.ErrHomeworkSubmitted) {
				skippedSubmitted++
				skippedQuestions += item.unanswered
				markCourseSubmitted(scan.courses, item)
				h.logger.Info("作业已提交，跳过", "homework", item.task.describe())
				continue
			}
			if isTokenInvalid(err) {
				return HomeworkState{Courses: scan.courses}, err
			}
			reason := "作业提交失败，已跳过"
			switch {
			case errors.Is(err, ErrAIUnanswerable):
				reason = "AI 无法完成作业，已跳过"
			case errors.Is(err, ErrAIInvalidAnswer), errors.Is(err, course.ErrUnsupportedQsnType):
				reason = "作业题目无法作答，已跳过"
			}
			// 无法作答或无法提交的作业不再重试，记录日志后继续处理其他作业。
			h.logger.Error(reason, "homework", item.task.describe(), "error", err)
			skipped[item.task.HomeworkPublishID] = struct{}{}
			skippedQuestions += item.unanswered
			markCourseSkipped(scan.courses, item)
			scan.skipped++
			continue
		}
		submittedQuestions += item.unanswered
		if item.unanswered == 0 {
			submittedHomeworks++
		}
		markCourseSubmitted(scan.courses, item)
	}

	var parts []string
	if submittedQuestions > 0 || submittedHomeworks > 0 {
		var done []string
		if submittedQuestions > 0 {
			done = append(done, fmt.Sprintf("%d 题", submittedQuestions))
		}
		if submittedHomeworks > 0 {
			done = append(done, fmt.Sprintf("%d 个作业", submittedHomeworks))
		}
		parts = append(parts, "已提交 "+strings.Join(done, "、"))
	}
	if noAI > 0 {
		parts = append(parts, fmt.Sprintf("%d 题待作答，未配置 AI Token", noAI))
	}
	if scan.skipped > 0 {
		parts = append(parts, fmt.Sprintf("%d 个作业已跳过", scan.skipped))
	}
	if skippedSubmitted > 0 {
		parts = append(parts, fmt.Sprintf("跳过 %d 个已提交作业", skippedSubmitted))
	}
	text := strings.Join(parts, "，")
	if text == "" {
		text = "暂无待作答作业"
	}
	state := HomeworkState{
		Status:  text + blockedSuffix,
		Pending: scan.unanswered - submittedQuestions - skippedQuestions,
		Courses: scan.courses,
	}
	if !emit(state) {
		return HomeworkState{}, ctx.Err()
	}
	return state, nil
}

// pendingHomework 是一份需要处理的作业：先答未作答的题（questions 可能为空），再交卷。
type pendingHomework struct {
	courseIndex int
	task        TaskInfo
	questions   []QuestionInfo
	unanswered  int
}

// courseHomeworkScan 是一次课程作业扫描的结果。
type courseHomeworkScan struct {
	courses    []CourseState     // 每门课程的作业情况
	pending    []pendingHomework // 需要作答/交卷的作业
	unanswered int               // 待作答题目总数
	blocked    int               // 已截止且未提交的作业数
	skipped    int               // 已确认无法完成、不再尝试的作业数
}

// scanCourses 逐门课程读取作业与作答情况，返回课程快照和需要处理的作业。
// 单门课程/单个作业出错时只标记该课程，不影响其他课程；token 失效会立即返回。
func (h *HomeworkService) scanCourses(ctx context.Context, token string, needInfos []course.NeedInfo, skipped map[string]struct{}) (courseHomeworkScan, error) {
	scan := courseHomeworkScan{courses: make([]CourseState, 0, len(needInfos))}
	for _, needInfo := range needInfos {
		if err := ctx.Err(); err != nil {
			return scan, err
		}
		courseIndex := len(scan.courses)
		summary := CourseState{Name: courseName(needInfo)}
		tasks, err := h.GetHomeworkID(ctx, token, needInfo)
		if err != nil {
			if isTokenInvalid(err) {
				summary.Error = "登录失效"
			} else {
				summary.Error = "查询失败"
			}
			scan.courses = append(scan.courses, summary)
			if isTokenInvalid(err) {
				return scan, err
			}
			h.logger.Error("查询课程作业失败", "course", describeNeedInfo(needInfo), "error", err)
			continue
		}
		summary.HasHomework = len(tasks) > 0
		for _, task := range tasks {
			if task.SubStatus != 0 {
				summary.Submitted++
				continue // 已提交/已批改，平台不允许再作答
			}
			if !task.Status {
				summary.Expired++
				scan.blocked++
				continue // 已截止且未提交，平台不再允许提交
			}
			if _, ok := skipped[task.HomeworkPublishID]; ok {
				summary.Skipped++
				scan.skipped++
				continue // 已确认无法完成，后续轮询不再尝试
			}
			homeworkInfos, err := h.GetQuestionIDAndStatus(ctx, token, []TaskInfo{task})
			if err != nil {
				summary.Warning = "部分作业读取失败"
				if isTokenInvalid(err) {
					scan.courses = append(scan.courses, summary)
					return scan, err
				}
				h.logger.Error("读取作业题目失败", "homework", task.describe(), "error", err)
				continue
			}
			if len(homeworkInfos) == 0 {
				continue // 作业没有题目
			}
			unanswered := 0
			for _, info := range homeworkInfos {
				if info.IsAnswer == 0 {
					unanswered++
				}
			}
			if unanswered == 0 {
				// 题目已答完但还没交卷，仍需要最后 POST 一次。
				scan.pending = append(scan.pending, pendingHomework{
					courseIndex: courseIndex,
					task:        task,
				})
				summary.PendingSubmit++
				continue
			}
			questions, err := h.GetQuestionInfo(ctx, token, homeworkInfos)
			if err != nil {
				if isTokenInvalid(err) {
					summary.Warning = "部分作业读取失败"
					scan.courses = append(scan.courses, summary)
					return scan, err
				}
				if errors.Is(err, course.ErrUnsupportedQsnType) {
					skipped[task.HomeworkPublishID] = struct{}{}
					summary.Skipped++
					scan.skipped++
					h.logger.Error("作业包含未知题型，已跳过", "homework", task.describe(), "error", err)
					continue
				}
				summary.Warning = "部分作业读取失败"
				h.logger.Error("读取题目详情失败", "homework", task.describe(), "error", err)
				continue
			}
			scan.pending = append(scan.pending, pendingHomework{
				courseIndex: courseIndex,
				task:        task,
				questions:   questions,
				unanswered:  unanswered,
			})
			scan.unanswered += unanswered
			summary.Pending += unanswered
		}
		scan.courses = append(scan.courses, summary)
	}
	return scan, nil
}

// markCourseSubmitted 把一份作业从待处理状态改成已提交。
func markCourseSubmitted(courses []CourseState, item pendingHomework) {
	if item.courseIndex < 0 || item.courseIndex >= len(courses) {
		return
	}
	c := &courses[item.courseIndex]
	if item.unanswered > 0 {
		if c.Pending >= item.unanswered {
			c.Pending -= item.unanswered
		} else {
			c.Pending = 0
		}
	} else if c.PendingSubmit > 0 {
		c.PendingSubmit--
	}
	c.Submitted++
}

// markCourseSkipped 把一份作业从待处理状态改成已跳过。
func markCourseSkipped(courses []CourseState, item pendingHomework) {
	if item.courseIndex < 0 || item.courseIndex >= len(courses) {
		return
	}
	c := &courses[item.courseIndex]
	if item.unanswered > 0 {
		if c.Pending >= item.unanswered {
			c.Pending -= item.unanswered
		} else {
			c.Pending = 0
		}
	} else if c.PendingSubmit > 0 {
		c.PendingSubmit--
	}
	c.Skipped++
}

// courseName 取课程名称；平台没有返回名称时给一个占位名，避免列表里出现空项。
func courseName(info course.NeedInfo) string {
	if name := strings.TrimSpace(info.CourseName); name != "" {
		return name
	}
	return "未命名课程"
}

func isTokenInvalid(err error) bool {
	return errors.Is(err, course.ErrTokenExpired) || errors.Is(err, course.ErrTokenEmpty)
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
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
