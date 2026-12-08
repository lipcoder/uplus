package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/lipcoder/uplus/internal/database"
	"github.com/lipcoder/uplus/server"
	"github.com/lipcoder/uplus/web"
)

const defaultDatabasePath = "accounts.db"

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	// 根上下文负责把 Ctrl+C/SIGTERM 传递给数据库、HTTP 请求和后台任务
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	// 数据库
	store, err := database.Open(ctx, defaultDatabasePath)
	if err != nil {
		if ctx.Err() != nil {
			logger.Info("收到退出信号，程序已停止")
			return
		}
		logger.Error("无法打开数据库", "error", err)
		os.Exit(1)
	}
	defer func(store *database.Store) {
		if err := store.Close(); err != nil {
			logger.Error("关闭数据库出错", "error", err)
		}
	}(store)
	logger.Info("数据库连接成功")

	// 后台任务：签到与做作业都由 server 管理，web 只负责外部接口
	client := &http.Client{Timeout: 20 * time.Second}
	srv := server.New(ctx, store, logger, client, server.Config{
		AIToken: os.Getenv("UPLUS_AI_TOKEN"),
	})
	srv.Start()
	defer srv.Stop()
	if os.Getenv("UPLUS_AI_TOKEN") == "" {
		logger.Warn("未配置 UPLUS_AI_TOKEN，做作业模块不会自动作答")
	}

	addr := "0.0.0.0:8097"
	if err := web.Run(ctx, srv, logger, addr); err != nil {
		logger.Error("Web 服务启动失败", "error", err)
		os.Exit(1)
	}
}
