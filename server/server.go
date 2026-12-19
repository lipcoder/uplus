// Package server 负责账号管理与后台任务：签到模块和做作业模块。
// 它不涉及 HTTP，web 包只作为调用方，把外部指令转发到这里。
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/lipcoder/uplus/internal/auth"
	"github.com/lipcoder/uplus/internal/course"
	"github.com/lipcoder/uplus/internal/database"
	"github.com/lipcoder/uplus/internal/homework"
	"github.com/lipcoder/uplus/internal/sign"
)

// ErrNotFound 表示账号不存在。
var ErrNotFound = database.ErrPersonNotFound

// signInCodeDisplayDuration 是签到码在页面上的最短展示时间。
const signInCodeDisplayDuration = 20 * time.Second

// Config 是 server 的启动参数，由 main.go 传入，零值会使用默认配置。
type Config struct {
	CourseBaseURL    string        // 课程/签到接口地址，默认 https://www.eduplus.net
	AuthBaseURL      string        // 认证接口地址，默认 https://uc.eduplus.net
	AIToken          string        // 做作业时调用 AI 的 token，未配置则不会自动作答
	PollInterval     time.Duration // 签到轮询间隔，默认 2s
	HomeworkInterval time.Duration // 作业轮询间隔，默认 30s
}

func (c Config) withDefaults() Config {
	if c.CourseBaseURL == "" {
		c.CourseBaseURL = "https://www.eduplus.net"
	}
	if c.AuthBaseURL == "" {
		c.AuthBaseURL = "https://uc.eduplus.net"
	}
	if c.PollInterval <= 0 {
		c.PollInterval = 2 * time.Second
	}
	if c.HomeworkInterval <= 0 {
		c.HomeworkInterval = 30 * time.Second
	}
	return c
}

// SignInStatus 是签到模块的运行状态。
type SignInStatus struct {
	Status           string `json:"status"`
	RemainingSeconds *int   `json:"remainingSeconds"`
	CourseSignInID   string `json:"courseSignInId"`
	SignInCode       string `json:"signInCode,omitempty"`
}

// CourseHomework 是一门课程的作业快照，用来回答“这门课程有没有作业”。
type CourseHomework struct {
	Name          string `json:"name"`              // 课程名称
	HasHomework   bool   `json:"hasHomework"`       // 平台是否发布了作业
	Pending       int    `json:"pending"`           // 待作答的题目数
	PendingSubmit int    `json:"pendingSubmit"`     // 题目已答完、等待交卷的作业数
	Submitted     int    `json:"submitted"`         // 已提交或已批改的作业数
	Skipped       int    `json:"skipped,omitempty"` // 无法作答或无法提交而跳过的作业数
	Expired       int    `json:"expired"`           // 已截止且未提交的作业数
	Error         string `json:"error,omitempty"`   // 读取失败的原因，正常为空
	Warning       string `json:"warning,omitempty"` // 部分作业读取失败等原因，不影响其余统计
	Label         string `json:"label"`             // 展示用的一句话，例如“2 题待答”
}

// HomeworkStatus 是作业模块的运行状态。
type HomeworkStatus struct {
	Status  string           `json:"status"`
	Pending int              `json:"pending"`
	Courses []CourseHomework `json:"courses,omitempty"` // 每门课程的作业情况，页面在表格下方单独展示
}

// PersonView 是账号与两个模块状态的快照，供 web 层直接输出。
type PersonView struct {
	ID              uint           `json:"id"`
	Phone           string         `json:"phone"`
	SignInEnabled   bool           `json:"signInEnabled"`
	HomeworkEnabled bool           `json:"homeworkEnabled"`
	Time            int            `json:"time"`
	LastTime        *time.Time     `json:"lastTime"`
	SignIn          SignInStatus   `json:"signIn"`
	Homework        HomeworkStatus `json:"homework"`
}

type status struct {
	signIn           SignInStatus
	homework         HomeworkStatus
	courses          []CourseHomework
	codeVisibleUntil time.Time
}

type job struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// finished 报告后台任务是否已经退出。
func (j *job) finished() bool {
	select {
	case <-j.done:
		return true
	default:
		return false
	}
}

// stopJob 取消并等待任务退出；必须在持有 Server.mu 时调用，任务本身不会获取 mu。
func stopJob(j *job) {
	if j == nil {
		return
	}
	j.cancel()
	<-j.done
}

type personJobs struct {
	signIn   *job
	homework *job
}

// Server 管理全部账号的签到与作业任务，并维护它们的内存状态。
type Server struct {
	ctx    context.Context
	store  *database.Store
	logger *slog.Logger
	cfg    Config
	client *http.Client

	person   *course.PersonService
	homework *homework.HomeworkService
	auth     *auth.AuthService
	sign     *sign.SignIn

	mu   sync.Mutex
	jobs map[uint]*personJobs

	statusMu sync.RWMutex
	statuses map[uint]*status

	captcha captchaLimiter // 验证码发送频率限制
}

// New 创建 Server；ctx 用来在进程退出时终止全部后台任务，
// client 由调用方注入，便于统一配置超时或替换实现。
func New(ctx context.Context, store *database.Store, logger *slog.Logger, client *http.Client, cfg Config) *Server {
	cfg = cfg.withDefaults()
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{
		ctx:      ctx,
		store:    store,
		logger:   logger,
		cfg:      cfg,
		client:   client,
		person:   course.NewPersonService(client, cfg.CourseBaseURL),
		homework: homework.NewHomeworkService(client, cfg.CourseBaseURL, logger),
		auth:     auth.NewAuthService(client, cfg.AuthBaseURL),
		sign:     sign.NewSignInService(client, cfg.CourseBaseURL),
		jobs:     make(map[uint]*personJobs),
		statuses: make(map[uint]*status),
	}
}

// Start 为已开启签到/作业的账号启动后台任务。
func (s *Server) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.store.All() {
		s.syncJobsLocked(p)
	}
}

// Stop 取消并等待全部后台任务退出。
func (s *Server) Stop() {
	s.mu.Lock()
	var jobs []*job
	for _, pj := range s.jobs {
		if pj.signIn != nil {
			jobs = append(jobs, pj.signIn)
		}
		if pj.homework != nil {
			jobs = append(jobs, pj.homework)
		}
	}
	s.jobs = make(map[uint]*personJobs)
	s.mu.Unlock()

	for _, j := range jobs {
		j.cancel()
	}
	for _, j := range jobs {
		<-j.done
	}
}

// People 返回全部账号及其当前状态。
func (s *Server) People() []PersonView {
	people := s.store.All()
	now := time.Now()
	s.statusMu.RLock()
	defer s.statusMu.RUnlock()
	views := make([]PersonView, 0, len(people))
	for _, p := range people {
		views = append(views, s.viewLocked(p, now))
	}
	return views
}

// Person 返回指定账号及其当前状态；账号不存在时 ok 为 false。
func (s *Server) Person(id uint) (PersonView, bool) {
	p, ok := s.store.PersonByID(id)
	if !ok {
		return PersonView{}, false
	}
	now := time.Now()
	s.statusMu.RLock()
	defer s.statusMu.RUnlock()
	return s.viewLocked(p, now), true
}

// AddPerson 认证并保存账号；手机号已存在时更新密码和 token。
func (s *Server) AddPerson(ctx context.Context, phone, password string) (PersonView, error) {
	phone = strings.TrimSpace(phone)
	if phone == "" || password == "" {
		return PersonView{}, errors.New("手机号和密码不能为空")
	}
	token, refreshToken, err := s.auth.AuthWithPassword(ctx, phone, password)
	if err != nil {
		return PersonView{}, fmt.Errorf("认证失败: %w", err)
	}
	return s.savePerson(ctx, phone, &password, token, refreshToken)
}

// savePerson 保存认证成功后的账号；password 为 nil 表示不保存密码（验证码登录）。
// 手机号已存在时只更新 token，不会清掉原来的密码。
func (s *Server) savePerson(ctx context.Context, phone string, password *string, token, refreshToken string) (PersonView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	person, exists := s.store.PersonByPhone(phone)
	if exists {
		if password != nil {
			if err := s.store.UpdatePassword(ctx, person.ID, password); err != nil {
				return PersonView{}, err
			}
		}
		if err := s.store.UpdateToken(ctx, person.ID, &token); err != nil {
			return PersonView{}, err
		}
		if err := s.store.UpdateRefreshToken(ctx, person.ID, &refreshToken); err != nil {
			return PersonView{}, err
		}
	} else {
		created, err := s.store.Add(ctx, phone, password)
		if err != nil {
			return PersonView{}, fmt.Errorf("保存账号失败: %w", err)
		}
		if err := s.store.UpdateToken(ctx, created.ID, &token); err != nil {
			return PersonView{}, err
		}
		if err := s.store.UpdateRefreshToken(ctx, created.ID, &refreshToken); err != nil {
			return PersonView{}, err
		}
		person = *created
	}

	if updated, ok := s.store.PersonByID(person.ID); ok {
		person = updated
	}
	s.syncJobsLocked(person)
	now := time.Now()
	s.statusMu.RLock()
	view := s.viewLocked(person, now)
	s.statusMu.RUnlock()
	return view, nil
}

// UpdateSettings 修改账号的签到/作业开关与签到时间，参数为 nil 表示不修改。
func (s *Server) UpdateSettings(ctx context.Context, id uint, signInEnabled, homeworkEnabled *bool, seconds *int) error {
	if signInEnabled == nil && homeworkEnabled == nil && seconds == nil {
		return errors.New("请提供要修改的设置")
	}
	if seconds != nil && (*seconds < 1 || *seconds > 86400) {
		return errors.New("签到时间必须是 1 到 86400 之间的整数秒")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	person, ok := s.store.PersonByID(id)
	if !ok {
		return ErrNotFound
	}
	if seconds != nil {
		if err := s.store.UpdateTime(ctx, id, *seconds); err != nil {
			return err
		}
		person.Time = *seconds
	}
	if signInEnabled != nil {
		if err := s.store.UpdateSignInEnabled(ctx, id, *signInEnabled); err != nil {
			return err
		}
		person.SignInEnabled = *signInEnabled
	}
	if homeworkEnabled != nil {
		if err := s.store.UpdateHomeworkEnabled(ctx, id, *homeworkEnabled); err != nil {
			return err
		}
		person.HomeworkEnabled = *homeworkEnabled
	}
	s.syncJobsLocked(person)
	return nil
}

// DeletePerson 删除账号并停止它的全部后台任务。
func (s *Server) DeletePerson(ctx context.Context, id uint) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if pj, ok := s.jobs[id]; ok {
		stopJob(pj.signIn)
		stopJob(pj.homework)
		delete(s.jobs, id)
	}
	if err := s.store.Delete(ctx, id); err != nil {
		return err
	}
	s.statusMu.Lock()
	delete(s.statuses, id)
	s.statusMu.Unlock()
	return nil
}

// syncJobsLocked 根据账号开关启动或停止后台任务；必须在持有 mu 时调用。
func (s *Server) syncJobsLocked(p database.Person) {
	pj := s.jobs[p.ID]
	if pj == nil {
		pj = &personJobs{}
	}

	if p.SignInEnabled {
		if pj.signIn == nil || pj.signIn.finished() {
			s.setSignInState(p.ID, "等待课程签到", nil, "")
			pj.signIn = s.startJobLocked(p.ID, true)
		}
	} else {
		stopJob(pj.signIn)
		pj.signIn = nil
		s.setSignInState(p.ID, "已关闭", nil, "")
	}

	if p.HomeworkEnabled {
		if pj.homework == nil || pj.homework.finished() {
			s.setHomeworkState(p.ID, "等待作业", 0)
			s.setHomeworkCourses(p.ID, nil)
			pj.homework = s.startJobLocked(p.ID, false)
		}
	} else {
		stopJob(pj.homework)
		pj.homework = nil
		s.setHomeworkState(p.ID, "已关闭", 0)
		s.setHomeworkCourses(p.ID, nil)
	}

	if pj.signIn == nil && pj.homework == nil {
		delete(s.jobs, p.ID)
	} else {
		s.jobs[p.ID] = pj
	}
}

func (s *Server) startJobLocked(id uint, signIn bool) *job {
	ctx, cancel := context.WithCancel(s.ctx)
	j := &job{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(j.done)
		if signIn {
			s.runSignIn(ctx, id)
		} else {
			s.runHomework(ctx, id)
		}
	}()
	return j
}

// reauth 重新获取 token 并写回数据库，同时更新传入的账号快照。
func (s *Server) reauth(ctx context.Context, p *database.Person) error {
	if p.Password == nil || *p.Password == "" {
		return errors.New("登录已失效，且没有保存密码（验证码登录），无法自动重新认证")
	}
	token, refreshToken, err := s.auth.AuthWithPassword(ctx, p.Phone, *p.Password)
	if err != nil {
		return fmt.Errorf("重新认证失败: %w", err)
	}
	if err := s.store.UpdateToken(ctx, p.ID, &token); err != nil {
		return err
	}
	if err := s.store.UpdateRefreshToken(ctx, p.ID, &refreshToken); err != nil {
		return err
	}
	p.Token = &token
	p.RefreshToken = &refreshToken
	return nil
}

func isTokenInvalid(err error) bool {
	return errors.Is(err, course.ErrTokenExpired) || errors.Is(err, course.ErrTokenEmpty)
}

func tokenOf(p database.Person) string {
	if p.Token == nil {
		return ""
	}
	return *p.Token
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func (s *Server) ensureStatusLocked(id uint) *status {
	st := s.statuses[id]
	if st == nil {
		st = &status{}
		s.statuses[id] = st
	}
	return st
}

// setSignInState 更新签到状态，保留当前显示的签到码。
func (s *Server) setSignInState(id uint, text string, remaining *int, signInID string) {
	s.statusMu.Lock()
	defer s.statusMu.Unlock()
	st := s.ensureStatusLocked(id)
	st.signIn.Status = text
	st.signIn.RemainingSeconds = remaining
	st.signIn.CourseSignInID = signInID
}

// setSignInCode 签到码独立于运行状态保留，至少显示 20 秒，课程仍在进行时继续显示。
func (s *Server) setSignInCode(id uint, code string, remaining int) {
	if code == "" || code == "200" {
		return
	}
	visible := time.Duration(remaining) * time.Second
	if visible < signInCodeDisplayDuration {
		visible = signInCodeDisplayDuration
	}
	s.statusMu.Lock()
	defer s.statusMu.Unlock()
	st := s.ensureStatusLocked(id)
	st.signIn.SignInCode = code
	st.codeVisibleUntil = time.Now().Add(visible)
}

func (s *Server) setHomeworkState(id uint, text string, pending int) {
	s.statusMu.Lock()
	defer s.statusMu.Unlock()
	st := s.ensureStatusLocked(id)
	st.homework.Status = text
	st.homework.Pending = pending
}

// setHomeworkCourses 保存最近一次扫描到的课程作业快照，页面通过它展示每门课程的情况。
func (s *Server) setHomeworkCourses(id uint, courses []CourseHomework) {
	s.statusMu.Lock()
	defer s.statusMu.Unlock()
	st := s.ensureStatusLocked(id)
	st.courses = courses
}

// viewLocked 组合账号与状态；调用方必须持有 statusMu 读锁。
func (s *Server) viewLocked(p database.Person, now time.Time) PersonView {
	v := PersonView{
		ID:              p.ID,
		Phone:           p.Phone,
		SignInEnabled:   p.SignInEnabled,
		HomeworkEnabled: p.HomeworkEnabled,
		Time:            p.Time,
		LastTime:        p.LastTime,
	}
	if st := s.statuses[p.ID]; st != nil {
		v.SignIn = st.signIn
		if !now.Before(st.codeVisibleUntil) {
			v.SignIn.SignInCode = ""
		}
		v.Homework = st.homework
		v.Homework.Courses = st.courses
	}
	if !p.SignInEnabled {
		v.SignIn = SignInStatus{Status: "已关闭"}
	} else if v.SignIn.Status == "" {
		v.SignIn.Status = "等待课程签到"
	}
	if !p.HomeworkEnabled {
		v.Homework = HomeworkStatus{Status: "已关闭"}
	} else if v.Homework.Status == "" {
		v.Homework.Status = "等待作业"
	}
	return v
}
