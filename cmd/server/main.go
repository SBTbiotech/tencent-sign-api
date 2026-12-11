package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gin-demo/internal/config"
	"gin-demo/internal/controller"
	"gin-demo/internal/repository"
	"gin-demo/internal/router"
	"gin-demo/internal/service"
)

// serverAddress 是服务监听地址。
const serverAddress = ":8080"

func main() {
	cfg := config.Load()

	signPlatformRepository, err := repository.NewSignPlatformRepository(cfg)
	if err != nil {
		log.Fatalf("init sign platform repository: %v", err)
	}

	signFlowService := service.NewSignFlowService(signPlatformRepository, service.SignFlowServiceOption{
		SelfOrgName:    cfg.OrgName,
		SelfOrgID:      cfg.ProxyOrganizationOpenID,
		SelfOperatorID: cfg.ProxyOperatorOpenID,
	})
	signFlowController := controller.NewSignFlowController(signFlowService)
	engine := router.New(signFlowController)

	server := &http.Server{
		Addr:              serverAddress,
		Handler:           engine,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Println("listen", serverAddress)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()

	// 优雅关闭：收到 Ctrl+C / SIGTERM 后给在途请求 10 秒收尾时间。
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("shutting down")

	shutdownContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownContext); err != nil {
		log.Printf("shutdown: %v", err)
	}
}
