// Command server 启动 UPLUS 的 API 服务：只提供 HTTP JSON 接口，不包含网页。
// 服务端和数据库仍然管理多个 U+ 账号；每个客户端登录后拿到自己的会话 token，
// 只能读写 token 对应的那个账号。
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/lipcoder/uplus/api"
	"github.com/lipcoder/uplus/internal/database"
	"github.com/lipcoder/uplus/server"
)

const (
	defaultAddr         = "0.0.0.0:8097"
	defaultDatabasePath = "./data/accounts.db"
)

// envOr 返回环境变量的值，没有设置或只有空白时使用默认值。
func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	// 根上下文负责把 Ctrl+C/SIGTERM 传递给数据库、HTTP 请求和后台任务。
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	// 数据库仍是原来的多人账号库（persons 表），不改表结构。
	store, err := database.Open(ctx, envOr("UPLUS_DB", defaultDatabasePath))
	if err != nil {
		if ctx.Err() != nil {
			logger.Info("收到退出信号，程序已停止")
			return
		}
		logger.Error("无法打开数据库", "error", err)
		os.Exit(1)
	}
	defer func() {
		if err := store.Close(); err != nil {
			logger.Error("关闭数据库出错", "error", err)
		}
	}()
	logger.Info("数据库连接成功")

	aiToken := strings.TrimSpace(os.Getenv("UPLUS_AI_TOKEN"))
	if aiToken == "" {
		logger.Warn("未配置 UPLUS_AI_TOKEN，做作业模块不会自动作答")
	}

	// 后台任务：签到与做作业都由 server 管理，api 只负责外部接口。
	client := &http.Client{Timeout: 60 * time.Second}
	srv := server.New(ctx, store, logger, client, server.Config{
		AIToken:       aiToken,
		CourseBaseURL: strings.TrimSpace(os.Getenv("UPLUS_COURSE_BASE_URL")),
		AuthBaseURL:   strings.TrimSpace(os.Getenv("UPLUS_AUTH_BASE_URL")),
	})
	srv.Start()
	defer srv.Stop()

	// 会话 token 的签名密钥。不配置时每次启动随机生成，重启后所有客户端都需要重新登录；
	// 生产环境请固定设置一个足够长的随机值（例如 openssl rand -hex 32）。
	tokenSecret := strings.TrimSpace(os.Getenv("UPLUS_TOKEN_SECRET"))
	if tokenSecret == "" {
		logger.Warn("未配置 UPLUS_TOKEN_SECRET，重启后客户端需要重新登录")
	}

	// 纯 API 服务（JSON），没有网页。
	addr := envOr("UPLUS_ADDR", defaultAddr)
	if err := api.Run(ctx, srv, logger, addr, api.Config{TokenSecret: tokenSecret}); err != nil {
		logger.Error("API 服务启动失败", "error", err)
		os.Exit(1)
	}
}
