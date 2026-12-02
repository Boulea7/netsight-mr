package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/actions"
	"github.com/Boulea7/netsight-mr/bridge/internal/config"
	"github.com/Boulea7/netsight-mr/bridge/internal/mdns"
	"github.com/Boulea7/netsight-mr/bridge/internal/pairing"
	"github.com/Boulea7/netsight-mr/bridge/internal/server"
	"github.com/Boulea7/netsight-mr/bridge/internal/stream"
	"github.com/Boulea7/netsight-mr/bridge/internal/telemetry"
)

func main() {
	var (
		listenFlag    = flag.String("listen", ":9477", "HTTP/WebSocket listen address")
		demoFlag      = flag.Bool("demo", false, "run in synthetic SimGrid demo mode with procedural HUD frames")
		configFlag    = flag.String("config", "", "path to YAML allowlist config file (defaults to built-in demo config)")
		pairCodeFlag  = flag.String("pair-code", "", "optional explicit 6-digit pairing code (default: random ephemeral code)")
		flvURLFlag     = flag.String("flv-url", "", "optional OBS HTTP-FLV or MJPEG relay source URL")
		flvDeviceFlag  = flag.String("flv-device", "workstation-mac", "device ID to bind --flv-url relay frames")
		rtspURLFlag    = flag.String("rtsp-url", "", "optional IP camera RTSP/RTSPS relay source URL")
		rtspDeviceFlag = flag.String("rtsp-device", "camera-uplink", "device ID to bind --rtsp-url relay frames")
		liveScreen     = flag.Bool("live-screen", false, "capture live macOS screen frames for workstation device (non-demo mode)")
		mdnsFlag      = flag.Bool("mdns", true, "advertise _netsight._tcp via zero-dependency mDNS")
		intervalFlag  = flag.Duration("telemetry-interval", 0, "telemetry WebSocket push interval override (e.g. 500ms)")
		versionFlag   = flag.Bool("version", false, "print version and exit")
	)
	flag.Parse()

	if *versionFlag {
		fmt.Printf("%s %s\n", server.ServiceName, server.ServiceVersion)
		return
	}

	var (
		cfg *config.Config
		err error
	)
	if *configFlag != "" {
		cfg, err = config.LoadFile(*configFlag)
		if err != nil {
			log.Fatalf("load config failed: %v", err)
		}
	} else {
		cfg = config.DefaultDemoConfig()
	}

	listenAddr := cfg.Server.Listen
	if *listenFlag != "" {
		listenAddr = *listenFlag
	}

	telemetryInterval := time.Duration(cfg.Server.TelemetryIntervalMS) * time.Millisecond
	if *intervalFlag > 0 {
		telemetryInterval = *intervalFlag
	}

	pairMgr, err := pairing.NewManager(pairing.Options{
		FixedCode:  *pairCodeFlag,
		CodeTTL:    time.Duration(cfg.Server.PairCodeTTLSec) * time.Second,
		SessionTTL: time.Duration(cfg.Server.SessionTTLSec) * time.Second,
	})
	if err != nil {
		log.Fatalf("initialize pairing failed: %v", err)
	}

	engine := actions.NewEngine(actions.Options{
		Config:   cfg,
		Pairing:  pairMgr,
		DemoMode: *demoFlag,
	})
	collector := telemetry.NewCollector(engine, *demoFlag, nil)
	hub := telemetry.NewHub(collector, engine, telemetryInterval)
	relaySources := make(map[string]string)
	for _, dev := range cfg.Devices {
		if dev.StreamSource != "" {
			relaySources[dev.ID] = dev.StreamSource
		}
	}
	streamMgr := stream.NewManager(stream.Options{
		Engine:       engine,
		Collector:    collector,
		DemoMode:     *demoFlag,
		LiveScreen:   *liveScreen,
		FLVURL:       *flvURLFlag,
		FLVDeviceID:  *flvDeviceFlag,
		RTSPURL:      *rtspURLFlag,
		RTSPDeviceID: *rtspDeviceFlag,
		RelaySources: relaySources,
	})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go hub.Run(ctx)
	streamMgr.StartRelay(ctx)

	srv := server.New(server.Dependencies{
		Config:    cfg,
		Pairing:   pairMgr,
		Engine:    engine,
		Collector: collector,
		Hub:       hub,
		Stream:    streamMgr,
		DemoMode:  *demoFlag,
	})

	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		log.Fatalf("listen %s failed: %v", listenAddr, err)
	}

	port := extractPort(ln.Addr().String(), 9477)
	mode := "live"
	if *demoFlag {
		mode = "demo"
	}

	var mdnsAdv *mdns.Advertiser
	if *mdnsFlag && cfg.MDNS.Enabled {
		adv, merr := mdns.Start(mdns.ServiceConfig{
			InstanceName: cfg.MDNS.ServiceName,
			ServiceType:  cfg.MDNS.ServiceType,
			Port:         port,
			TXT: []string{
				"version=" + server.ServiceVersion,
				"mode=" + mode,
				"api=/api/v1",
				"ws=/ws/telemetry",
			},
		})
		if merr != nil {
			log.Printf("mdns advertisement unavailable (continuing without mDNS): %v", merr)
		} else {
			mdnsAdv = adv
			defer func() { _ = mdnsAdv.Close() }()
		}
	}

	code, codeExp := pairMgr.CurrentCode()
	log.Printf("=======================================================")
	log.Printf(" NetSight MR — %s v%s", server.ServiceName, server.ServiceVersion)
	log.Printf(" Listen   : http://%s (mode=%s)", ln.Addr().String(), mode)
	log.Printf(" mDNS     : %s (enabled=%v)", cfg.MDNS.ServiceType, mdnsAdv != nil)
	log.Printf(" Pair Code: %s (valid until %s)", code, codeExp.UTC().Format(time.RFC3339))
	log.Printf(" Devices  : %d allowlisted targets", len(cfg.Devices))
	log.Printf("=======================================================")

	httpSrv := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- httpSrv.Serve(ln)
	}()

	select {
	case <-ctx.Done():
		log.Printf("shutting down %s...", server.ServiceName)
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutCtx)
	case err := <-errCh:
		if err != nil && err != http.ErrServerClosed {
			log.Fatalf("http server error: %v", err)
		}
	}
}

func extractPort(addr string, fallback int) int {
	_, p, err := net.SplitHostPort(addr)
	if err != nil {
		return fallback
	}
	n, err := strconv.Atoi(p)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}
