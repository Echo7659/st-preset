package main

import (
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"time"

	"stpreset/internal/config"
	"stpreset/internal/httpapi"
	"stpreset/internal/store"
	webassets "stpreset/web"
)

func main() {
	configuration := config.Load()
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	database, err := store.Open(configuration.DataDirectory)
	if err != nil {
		logger.Error("数据库初始化失败", "error", err)
		os.Exit(1)
	}
	defer database.Close()

	staticRoot, err := fs.Sub(webassets.Dist, "dist")
	if err != nil {
		logger.Error("前端资源初始化失败", "error", err)
		os.Exit(1)
	}

	server := &http.Server{
		Addr:              configuration.ListenAddress,
		Handler:           httpapi.New(database, staticRoot, logger),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	logger.Info("预设中间件已启动", "address", "http://"+configuration.ListenAddress, "data", configuration.DataDirectory)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("HTTP 服务退出", "error", err)
		os.Exit(1)
	}
}
