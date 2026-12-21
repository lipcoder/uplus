package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/lipcoder/uplus/frontend"
	"github.com/lipcoder/uplus/server"
)

// PersonView 是返回给前端的账号视图，手机号在这里脱敏。
type PersonView struct {
	ID              uint                  `json:"id"`
	MaskedPhone     string                `json:"maskedPhone"`
	SignInEnabled   bool                  `json:"signInEnabled"`
	HomeworkEnabled bool                  `json:"homeworkEnabled"`
	Time            int                   `json:"time"`
	LastTime        *time.Time            `json:"lastTime"`
	SignIn          server.SignInStatus   `json:"signIn"`
	Homework        server.HomeworkStatus `json:"homework"`
}

type api struct {
	server *server.Server
	logger *slog.Logger
}

// Run 启动 HTTP 服务；业务全部由 server 完成，这里只负责接口与页面。
func Run(ctx context.Context, srv *server.Server, logger *slog.Logger, addr string) error {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer listener.Close()

	a := &api{server: srv, logger: logger}
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           a.handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       2 * time.Minute,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       60 * time.Second,
	}

	stopped := make(chan struct{})
	defer close(stopped)
	go func() {
		select {
		case <-ctx.Done():
		case <-stopped:
			return
		}
		shutdownCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			logger.Error("关闭 Web 服务失败", "error", err)
		}
	}()

	logger.Info("Web 管理已启动", "url", "http://"+listener.Addr().String())
	err = httpServer.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (a *api) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.index)
	mux.HandleFunc("GET /src/", a.asset)
	mux.HandleFunc("GET /api/accounts", a.list)
	mux.HandleFunc("POST /api/accounts", a.add)
	mux.HandleFunc("POST /api/accounts/captcha", a.sendCaptcha)
	mux.HandleFunc("PATCH /api/accounts/{id}", a.settings)
	mux.HandleFunc("DELETE /api/accounts/{id}", a.remove)
	mux.HandleFunc("GET /api/accounts/{id}/experiment-courses", a.experimentCourses)
	mux.HandleFunc("GET /api/accounts/{id}/experiment-classmates", a.experimentClassmates)
	mux.HandleFunc("GET /api/accounts/{id}/experiments", a.experiments)
	mux.HandleFunc("POST /api/accounts/{id}/experiment-reports", a.uploadExperimentReport)
	mux.HandleFunc("GET /api/accounts/{id}/experiment-reports/download-url", a.experimentReportDownloadURL)
	return http.NewCrossOriginProtection().Handler(mux)
}

// index 返回独立前端的 HTML 入口。页面本身不内联样式和脚本。
func (a *api) index(w http.ResponseWriter, r *http.Request) {
	page, err := fs.ReadFile(frontend.Files(), "index.html")
	if err != nil {
		http.Error(w, "页面资源不可用", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(page)
}

// asset 提供前端 src/ 下的 CSS、ES 模块和图片等静态资源。
// 仅允许已知的静态扩展名，避免把目录或内部文件暴露出去。
func (a *api) asset(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if !fs.ValidPath(name) {
		http.NotFound(w, r)
		return
	}
	contentType, ok := staticContentType(name)
	if !ok {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(frontend.Files(), name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}

func staticContentType(name string) (string, bool) {
	switch path.Ext(name) {
	case ".css":
		return "text/css; charset=utf-8", true
	case ".js":
		return "text/javascript; charset=utf-8", true
	case ".svg":
		return "image/svg+xml", true
	case ".png":
		return "image/png", true
	case ".jpg", ".jpeg":
		return "image/jpeg", true
	case ".webp":
		return "image/webp", true
	case ".ico":
		return "image/x-icon", true
	case ".woff2":
		return "font/woff2", true
	default:
		return "", false
	}
}

func jsonResponse(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func fail(w http.ResponseWriter, status int, message string) {
	jsonResponse(w, status, map[string]string{"error": message})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if strings.Split(r.Header.Get("Content-Type"), ";")[0] != "application/json" {
		fail(w, http.StatusUnsupportedMediaType, "请使用 JSON 请求")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		fail(w, http.StatusBadRequest, "请求数据格式错误")
		return false
	}
	if err := d.Decode(new(any)); err != io.EOF {
		fail(w, http.StatusBadRequest, "请求只能包含一个 JSON 对象")
		return false
	}
	return true
}

func maskedPhone(phone string) string {
	chars := []rune(phone)
	if len(chars) <= 7 {
		return strings.Repeat("*", len(chars))
	}
	return string(chars[:3]) + "**" + string(chars[len(chars)-4:])
}

// logAction 记录操作者通过接口完成的动作，直接输出到日志，不落库。
func (a *api) logAction(r *http.Request, action string, attrs ...any) {
	args := []any{"action", action, "remote", remoteIP(r)}
	args = append(args, attrs...)
	a.logger.Info("操作记录", args...)
}

// remoteIP 取操作者的来源 IP，不信任代理头。
func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (a *api) list(w http.ResponseWriter, r *http.Request) {
	people := a.server.People()
	views := make([]PersonView, 0, len(people))
	for _, p := range people {
		masked := maskedPhone(p.Phone)
		p.SignIn.Status = strings.ReplaceAll(p.SignIn.Status, p.Phone, masked)
		p.Homework.Status = strings.ReplaceAll(p.Homework.Status, p.Phone, masked)
		views = append(views, PersonView{
			ID:              p.ID,
			MaskedPhone:     masked,
			SignInEnabled:   p.SignInEnabled,
			HomeworkEnabled: p.HomeworkEnabled,
			Time:            p.Time,
			LastTime:        p.LastTime,
			SignIn:          p.SignIn,
			Homework:        p.Homework,
		})
	}
	jsonResponse(w, http.StatusOK, views)
}

// sendCaptcha 给手机号发送登录验证码，发送频率由 server 限制。
func (a *api) sendCaptcha(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Phone string `json:"phone"`
	}
	if !decode(w, r, &input) {
		return
	}
	phone := strings.TrimSpace(input.Phone)
	if phone == "" {
		fail(w, http.StatusBadRequest, "手机号不能为空")
		return
	}
	if err := a.server.SendCaptcha(r.Context(), phone); err != nil {
		a.logger.Error("发送验证码失败", "phone", maskedPhone(phone), "error", err)
		switch {
		case errors.Is(err, server.ErrCaptchaTooFrequent):
			fail(w, http.StatusTooManyRequests, err.Error())
		case errors.Is(err, server.ErrInvalidPhone):
			fail(w, http.StatusBadRequest, err.Error())
		default:
			fail(w, http.StatusBadGateway, "验证码发送失败，请稍后重试")
		}
		return
	}
	a.logAction(r, "发送验证码", "phone", maskedPhone(phone))
	jsonResponse(w, http.StatusOK, map[string]string{"message": "验证码已发送"})
}

func (a *api) add(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Phone    string `json:"phone"`
		Password string `json:"password"`
		Captcha  string `json:"captcha"`
	}
	if !decode(w, r, &input) {
		return
	}
	phone := strings.TrimSpace(input.Phone)
	if phone == "" {
		fail(w, http.StatusBadRequest, "手机号不能为空")
		return
	}

	// 带验证码时走验证码登录，否则走原来的密码登录。
	if captcha := strings.TrimSpace(input.Captcha); captcha != "" {
		view, err := a.server.AddPersonWithCaptcha(r.Context(), phone, captcha)
		if err != nil {
			a.logger.Error("验证码登录失败", "error", err)
			fail(w, http.StatusBadRequest, err.Error())
			return
		}
		a.logAction(r, "验证码登录", "id", view.ID, "phone", maskedPhone(view.Phone))
		jsonResponse(w, http.StatusOK, map[string]string{"message": "账号已保存"})
		return
	}

	if input.Password == "" {
		fail(w, http.StatusBadRequest, "手机号和密码不能为空")
		return
	}
	view, err := a.server.AddPerson(r.Context(), phone, input.Password)
	if err != nil {
		a.logger.Error("添加账号失败", "error", err)
		fail(w, http.StatusBadRequest, "认证失败，请检查手机号和密码后重试")
		return
	}
	a.logAction(r, "添加账号", "id", view.ID, "phone", maskedPhone(view.Phone))
	jsonResponse(w, http.StatusOK, map[string]string{"message": "账号已保存"})
}

func (a *api) settings(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 32)
	if err != nil || id == 0 {
		fail(w, http.StatusNotFound, "账号不存在")
		return
	}
	var input struct {
		SignInEnabled   *bool `json:"signInEnabled"`
		HomeworkEnabled *bool `json:"homeworkEnabled"`
		Time            *int  `json:"time"`
	}
	if !decode(w, r, &input) {
		return
	}
	if err := a.server.UpdateSettings(r.Context(), uint(id), input.SignInEnabled, input.HomeworkEnabled, input.Time); err != nil {
		if errors.Is(err, server.ErrNotFound) {
			fail(w, http.StatusNotFound, "账号不存在")
			return
		}
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	attrs := []any{"id", uint(id)}
	if input.SignInEnabled != nil {
		attrs = append(attrs, "signInEnabled", *input.SignInEnabled)
	}
	if input.HomeworkEnabled != nil {
		attrs = append(attrs, "homeworkEnabled", *input.HomeworkEnabled)
	}
	if input.Time != nil {
		attrs = append(attrs, "time", *input.Time)
	}
	a.logAction(r, "修改设置", attrs...)
	jsonResponse(w, http.StatusOK, map[string]string{"message": "设置已保存"})
}

func (a *api) remove(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 32)
	if err != nil || id == 0 {
		fail(w, http.StatusNotFound, "账号不存在")
		return
	}
	if err := a.server.DeletePerson(r.Context(), uint(id)); err != nil {
		if errors.Is(err, server.ErrNotFound) {
			fail(w, http.StatusNotFound, "账号不存在")
			return
		}
		a.logger.Error("删除账号失败", "error", err)
		fail(w, http.StatusInternalServerError, "删除账号失败")
		return
	}
	a.logAction(r, "删除账号", "id", uint(id))
	jsonResponse(w, http.StatusOK, map[string]string{"message": "账号已删除"})
}
