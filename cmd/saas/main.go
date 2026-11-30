package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"quantsaas/internal/saas/api"
	"quantsaas/internal/saas/auth"
	"quantsaas/internal/saas/backtest"
	"quantsaas/internal/saas/computetask"
	"quantsaas/internal/saas/config"
	controlresearchsvc "quantsaas/internal/saas/controlresearch"
	saascron "quantsaas/internal/saas/cron"
	dynamicparamsvc "quantsaas/internal/saas/dynamicparam"
	"quantsaas/internal/saas/epoch"
	"quantsaas/internal/saas/ga"
	geometrysvc "quantsaas/internal/saas/geometry"
	"quantsaas/internal/saas/instance"
	klineinversesvc "quantsaas/internal/saas/klineinverse"
	"quantsaas/internal/saas/marketdata"
	parameterresearchsvc "quantsaas/internal/saas/parameterresearch"
	perturbationsvc "quantsaas/internal/saas/perturbation"
	robustnesssvc "quantsaas/internal/saas/robustness"
	"quantsaas/internal/saas/store"
	"quantsaas/internal/saas/ws"

	"go.uber.org/zap"
)

func main() {
	defaultConfigPath := strings.TrimSpace(os.Getenv("CONFIG_PATH"))
	if defaultConfigPath == "" {
		defaultConfigPath = "config.yaml"
	}
	configPath := flag.String("config", defaultConfigPath, "path to config yaml")
	flag.Parse()

	logger, _ := zap.NewProduction()
	defer logger.Sync()

	cfg, err := config.Load(*configPath)
	if err != nil {
		logger.Fatal("load config failed", zap.String("config", *configPath), zap.Error(err))
	}

	db, err := store.NewDB(cfg.Database)
	if err != nil {
		logger.Fatal("init db failed", zap.String("driver", cfg.Database.ResolveDriver()), zap.Error(err))
	}
	sqlDB, _ := db.DB.DB()
	defer sqlDB.Close()

	ctx := context.Background()
	if err := marketdata.SeedResearchInstruments(ctx, db.DB); err != nil {
		logger.Fatal("seed research instruments failed", zap.Error(err))
	}
	redisClient, err := store.NewRedis(ctx, cfg.Redis)
	if err != nil {
		logger.Fatal("init redis failed", zap.Error(err))
	}
	if redisClient != nil {
		defer redisClient.Close()
	} else {
		logger.Info("redis disabled; running without external cache")
	}

	authService, err := auth.NewService(cfg.JWT)
	if err != nil {
		logger.Fatal("init auth failed", zap.Error(err))
	}

	hub := ws.NewHub(db.DB, authService, logger)
	instanceManager := instance.NewManager(db.DB, nil, hub, logger)
	marketDataService := marketdata.NewService(db.DB, nil)
	genomeStore := ga.NewGormGenomeStore(db.DB)
	evolutionEngine := ga.NewEvolutionEngine(ga.NewSigmoidDCAEvolvable(), genomeStore)
	epochService := epoch.NewService(db.DB, evolutionEngine, logger)
	evolutionHandler := api.NewEvolutionHandler(cfg.AppRole, db.DB, redisClient, epochService)
	computeRegistry := computetask.NewRegistry()
	backtestService := backtest.NewService(db.DB)
	for _, executor := range []computetask.Executor{
		robustnesssvc.NewPointExecutor(db.DB),
		dynamicparamsvc.NewTrainExecutor(db.DB),
		dynamicparamsvc.NewMaterializeExecutor(db.DB, backtestService),
		geometrysvc.NewExecutor(db.DB),
		controlresearchsvc.NewExecutor(db.DB, backtestService),
		parameterresearchsvc.NewSurrogateExecutor(),
		marketdata.NewRecompositionPreviewExecutor(marketDataService),
		marketdata.NewRecompositionExpandExecutor(marketDataService),
		marketdata.NewRecompositionAuditExecutor(marketDataService),
		marketdata.NewRecompositionPublishExecutor(marketDataService),
		klineinversesvc.NewCalibrationExecutor(db.DB),
		klineinversesvc.NewSearchExecutor(db.DB, backtestService),
		perturbationsvc.NewVariantExecutor(db.DB),
		perturbationsvc.NewRunExecutor(db.DB, backtestService),
	} {
		if err := computeRegistry.Register(executor); err != nil {
			logger.Fatal("register market-data compute executor failed", zap.Error(err))
		}
	}
	computeOptions := computetask.Options{
		Workers: cfg.Compute.Workers, SoftItemLimit: cfg.Compute.SoftItemLimit,
		HardItemLimit: cfg.Compute.HardItemLimit,
		LeaseDuration: time.Duration(cfg.Compute.LeaseSeconds) * time.Second,
		PollInterval:  time.Duration(cfg.Compute.PollMilliseconds) * time.Millisecond,
	}
	computeTasks, err := computetask.NewService(db.DB, computeRegistry, computeOptions, logger)
	if err != nil {
		logger.Fatal("init compute task service failed", zap.Error(err))
	}
	marketDataService.SetComputeTasks(computeTasks)
	robustnessStudies := robustnesssvc.NewService(db.DB, computeTasks)
	dynamicParameterStudies := dynamicparamsvc.NewService(db.DB, computeTasks)
	geometryStudies := geometrysvc.NewService(db.DB, computeTasks)
	parameterResearch := parameterresearchsvc.NewService(db.DB, computeTasks, robustnessStudies)
	perturbationStudies := perturbationsvc.NewService(db.DB, computeTasks, parameterResearch)
	controlResearch := controlresearchsvc.NewService(db.DB, computeTasks, parameterResearch)
	klineInverse := klineinversesvc.NewService(db.DB, computeTasks, backtestService, parameterResearch)
	if err := computeTasks.Start(); err != nil {
		logger.Fatal("start compute task service failed", zap.Error(err))
	}

	router := api.NewRouter(api.RouterDeps{
		Config:            cfg,
		DB:                db.DB,
		Redis:             redisClient,
		Auth:              authService,
		InstanceManager:   instanceManager,
		EpochService:      epochService,
		EvolutionHandler:  evolutionHandler,
		ComputeTasks:      computeTasks,
		MarketData:        marketDataService,
		Robustness:        robustnessStudies,
		DynamicParameters: dynamicParameterStudies,
		Geometry:          geometryStudies,
		ParameterResearch: parameterResearch,
		ControlResearch:   controlResearch,
		KlineInverse:      klineInverse,
		Perturbation:      perturbationStudies,
		AgentStatus:       hub,
		WSHandler:         hub.HandleConnection,
	})

	scheduler := saascron.NewScheduler(instanceManager, marketDataService, logger)
	if err := scheduler.Start(); err != nil {
		logger.Fatal("start cron failed", zap.Error(err))
	}

	server := &http.Server{
		Addr:         cfg.Server.Addr,
		Handler:      router,
		ReadTimeout:  time.Duration(cfg.Server.ReadTimeoutSeconds) * time.Second,
		WriteTimeout: time.Duration(cfg.Server.WriteTimeoutSeconds) * time.Second,
	}

	go func() {
		logger.Info("SaaS server listening", zap.String("addr", cfg.Server.Addr), zap.String("db_driver", cfg.Database.ResolveDriver()))
		printAccessURLs(cfg.Server.Addr, cfg.Database.ResolveDriver())
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatal("http server failed", zap.Error(err))
		}
	}()

	waitForShutdown(logger, server, scheduler, computeTasks, hub)
}

func printAccessURLs(addr string, driver string) {
	port := "8080"
	if _, p, err := net.SplitHostPort(addr); err == nil && p != "" {
		port = p
	}
	fmt.Printf("\n==================================================\n")
	fmt.Printf("QuantSaaS 已啟動 (資料庫: %s)\n", driver)
	fmt.Printf("  本機網址:      http://localhost:%s\n", port)
	lanURLs, tailscaleURLs := discoverNetworkURLs(port)
	for _, u := range lanURLs {
		fmt.Printf("  手機區網網址:  %s\n", u)
	}
	for _, u := range tailscaleURLs {
		fmt.Printf("  Tailscale網址: %s\n", u)
	}
	fmt.Printf("提示：關閉此視窗或按 Ctrl+C 即完全退出並釋放記憶體。\n")
	fmt.Printf("==================================================\n\n")
}

func discoverNetworkURLs(port string) (lan []string, tailscale []string) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, nil
	}
	_, tailscaleCIDR, _ := net.ParseCIDR("100.64.0.0/10")
	seen := map[string]bool{}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, rawAddr := range addrs {
			ipNet, ok := rawAddr.(*net.IPNet)
			if !ok || ipNet.IP == nil {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() {
				continue
			}
			ipStr := ip4.String()
			if seen[ipStr] {
				continue
			}
			seen[ipStr] = true
			url := fmt.Sprintf("http://%s:%s", ipStr, port)
			if tailscaleCIDR != nil && tailscaleCIDR.Contains(ip4) {
				tailscale = append(tailscale, url)
			} else if ip4.IsPrivate() {
				lan = append(lan, url)
			}
		}
	}
	return lan, tailscale
}

func waitForShutdown(logger *zap.Logger, server *http.Server, scheduler *saascron.Scheduler, computeTasks *computetask.Service, hub *ws.Hub) {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	scheduler.Stop(ctx)
	if err := computeTasks.Shutdown(ctx); err != nil {
		logger.Warn("compute task shutdown failed", zap.Error(err))
	}
	hub.CloseAll()
	if err := server.Shutdown(ctx); err != nil {
		logger.Warn("http shutdown failed", zap.Error(err))
	}
}
