// Package api 提供 UPLUS 的 HTTP JSON 接口，供 Android / iOS 原生客户端调用。
// 它只有协议层职责：路由、鉴权、请求解析、响应与错误码；账号与任务业务由 server 包完成。
// 服务端仍支持多个 U+ 账号；每个客户端用登录后拿到的会话 token 访问，只能看到自己的账号。
// 服务端不提供任何 HTML 页面。
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/lipcoder/uplus/server"
)

// Config 是 API 层的配置。
type Config struct {
	// TokenSecret 是签发 / 校验客户端会话 token 的 HMAC 密钥（环境变量 UPLUS_TOKEN_SECRET）。
	// 为空时每次启动随机生成，服务重启后客户端需要重新登录。
	TokenSecret string
	// TokenTTL 是会话 token 的有效期；<= 0 时默认 30 天。
	TokenTTL time.Duration
}

// API 把 HTTP 请求转成对 server 的调用。
type API struct {
	server *server.Server
	logger *slog.Logger
	tokens *tokenSigner
	jobs   *uploadJobs
}

// New 构造 HTTP 处理器（不启动监听），方便测试以及嵌入其它进程。
func New(srv *server.Server, logger *slog.Logger, cfg Config) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	secret := []byte(cfg.TokenSecret)
	if len(secret) == 0 {
		logger.Warn("未配置 UPLUS_TOKEN_SECRET：本次启动使用随机会话密钥，重启后客户端需要重新登录")
		secret = randomSecret()
	}
	a := &API{
		server: srv,
		logger: logger,
		tokens: newTokenSigner(secret, cfg.TokenTTL),
		jobs:   newUploadJobs(),
	}
	return a.routes()
}

func (a *API) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.health)

	// 登录相关接口不需要 token。
	mux.HandleFunc("POST /api/v1/auth/captcha", a.sendCaptcha)
	mux.HandleFunc("POST /api/v1/auth/login/password", a.loginPassword)
	mux.HandleFunc("POST /api/v1/auth/login/captcha", a.loginCaptcha)
	mux.HandleFunc("POST /api/v1/auth/logout", a.requireAccount(a.logout))

	// 以下接口都需要 Authorization: Bearer <token>，且只操作 token 对应的那个账号。
	mux.HandleFunc("GET /api/v1/account", a.requireAccount(a.getAccount))
	mux.HandleFunc("PATCH /api/v1/account", a.requireAccount(a.updateAccount))

	mux.HandleFunc("GET /api/v1/experiment-courses", a.requireAccount(a.experimentCourses))
	mux.HandleFunc("GET /api/v1/experiment-classmates", a.requireAccount(a.experimentClassmates))
	mux.HandleFunc("GET /api/v1/experiments", a.requireAccount(a.experiments))
	mux.HandleFunc("POST /api/v1/experiment-reports", a.requireAccount(a.startExperimentReportUpload))
	mux.HandleFunc("GET /api/v1/experiment-reports/jobs/{jobId}", a.requireAccount(a.experimentReportUploadJob))
	mux.HandleFunc("GET /api/v1/experiment-reports/download-url", a.requireAccount(a.experimentReportDownloadURL))

	// 未匹配的路径统一返回 JSON，客户端不需要解析 Go 默认的纯文本 404。
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fail(w, http.StatusNotFound, "接口不存在")
	})

	// 拒绝浏览器跨站请求；原生客户端不带 Origin，不受影响。
	// optimize 负责 gzip 与 ETag/304，客户端每秒轮询时可以用 If-None-Match 省流量。
	return optimize(http.NewCrossOriginProtection().Handler(mux))
}

// Run 启动 HTTP API 服务，并在 ctx 结束时优雅关闭。
func Run(ctx context.Context, srv *server.Server, logger *slog.Logger, addr string, cfg Config) error {
	if logger == nil {
		logger = slog.Default()
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer listener.Close()

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           New(srv, logger, cfg),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       2 * time.Minute,
		WriteTimeout:      2 * time.Minute,
		// Cloudflare 会复用回源连接（可能保留约 100 秒），origin 的空闲超时必须更长，
		// 否则 Cloudflare 可能拿到一条刚被服务端关掉的连接。
		IdleTimeout: 3 * time.Minute,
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
			logger.Error("关闭 API 服务失败", "error", err)
		}
	}()

	logger.Info("UPLUS API 已启动", "addr", "http://"+listener.Addr().String())
	err = httpServer.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	jsonResponse(w, http.StatusOK, map[string]string{"status": "ok"})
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

// decode 读取一个 JSON 对象；只接受 application/json，最多 16KB，不允许未知字段。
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

// logAction 记录客户端通过接口完成的动作，直接输出到日志，不落库。
func (a *API) logAction(r *http.Request, action string, attrs ...any) {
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
