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
	"github.com/Boulea7/netsight-mr/bridge/internal/adapters"
	"github.com/Boulea7/netsight-mr/bridge/internal/config"
	"github.com/Boulea7/netsight-mr/bridge/internal/discovery"
	"github.com/Boulea7/netsight-mr/bridge/internal/mdns"
	"github.com/Boulea7/netsight-mr/bridge/internal/pairing"
	"github.com/Boulea7/netsight-mr/bridge/internal/server"
	"github.com/Boulea7/netsight-mr/bridge/internal/store"
	"github.com/Boulea7/netsight-mr/bridge/internal/stream"
	"github.com/Boulea7/netsight-mr/bridge/internal/telemetry"
)

func main() {
	var (
		// Default is empty on purpose: flag.Visit distinguishes an explicit
		// -listen from the unset state so the config file listen is respected.
		listenFlag    = flag.String("listen", "", "HTTP/WebSocket listen address (default: config server.listen or 127.0.0.1:9477; use :9477/0.0.0.0:9477 for explicit LAN exposure)")
		configFlag    = flag.String("config", "", "optional path to YAML allowlist config file")
		stateDirFlag  = flag.String("state-dir", "", "directory for chmod 600 credentials, anchors & sessions (default ~/.config/netsight-bridge)")
		pairCodeFlag  = flag.String("pair-code", "", "optional explicit 6-digit pairing code (default: random ephemeral code)")
		captureFlag   = flag.String("capture-input", "Capture screen 0:none", "macOS AVFoundation video capture input for live host streaming")
		flvURLFlag    = flag.String("flv-url", "", "optional OBS HTTP-FLV or MJPEG relay source URL")
		flvDeviceFlag = flag.String("flv-device", "local-host", "device ID to bind --flv-url relay frames")
		rtspURLFlag   = flag.String("rtsp-url", "", "optional IP camera RTSP/RTSPS relay source URL")
		rtspDevFlag   = flag.String("rtsp-device", "camera-rtsp", "device ID to bind --rtsp-url relay frames")
		mdnsFlag      = flag.Bool("mdns", true, "advertise _netsight._tcp via zero-dependency mDNS")
		discoveryFlag = flag.Bool("discovery", true, "discover LAN devices on startup and during background refreshes")
		scanInterval  = flag.Duration("scan-interval", 60*time.Second, "background LAN discovery refresh interval (0 to disable periodic rescans)")
		intervalFlag  = flag.Duration("telemetry-interval", 0, "telemetry WebSocket push interval override (e.g. 1s)")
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
		cfg = config.DefaultLiveConfig()
	}

	// An explicit -listen wins; otherwise the config file value (or the secure
	// loopback default) is used. The old non-empty flag default silently
	// overrode config files, which is fixed by flag.Visit detection (T14).
	listenFlagSet := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "listen" {
			listenFlagSet = true
		}
	})
	listenAddr := resolveListenAddr(*listenFlag, listenFlagSet, cfg.Server.Listen)
	loopbackOnly := isLoopbackListen(listenAddr)
	telemetryInterval := time.Duration(cfg.Server.TelemetryIntervalMS) * time.Millisecond
	if *intervalFlag > 0 {
		telemetryInterval = *intervalFlag
	}

	st, err := store.Open(*stateDirFlag)
	if err != nil {
		log.Fatalf("open persistent state store failed: %v", err)
	}

	pairMgr, err := pairing.NewManager(pairing.Options{
		FixedCode:  *pairCodeFlag,
		CodeTTL:    time.Duration(cfg.Server.PairCodeTTLSec) * time.Second,
		SessionTTL: time.Duration(cfg.Server.SessionTTLSec) * time.Second,
		Store:      st,
	})
	if err != nil {
		log.Fatalf("initialize pairing failed: %v", err)
	}

	// Build real multi-protocol adapter registry
	var hubRef *telemetry.Hub
	var engineRef *actions.Engine

	haAdapter := adapters.NewHomeAssistantAdapter(nil, func(evt adapters.StateChangeEvent) {
		if engineRef != nil {
			engineRef.UpdateDeviceState(evt.DeviceID, evt.Status, evt.State, evt.Metrics)
		}
		if hubRef != nil {
			hubRef.BroadcastDeviceState(evt)
		}
	})
	matterAdapter := adapters.NewMatterAdapter(haAdapter)
	miioAdapter := adapters.NewMiIOAdapter(st, haAdapter)
	onvifAdapter := adapters.NewONVIFAdapter(st, nil)
	webosAdapter := adapters.NewWebOSAdapter(st)
	tizenAdapter := adapters.NewTizenAdapter(st, nil)
	castAdapter := adapters.NewChromecastAdapter()
	airplayAdapter := adapters.NewAirPlayAdapter(nil)
	localHostAdapter := adapters.NewLocalHostAdapter(nil)
	sshAdapter := adapters.NewSSHAdapter(st)
	adbAdapter := adapters.NewADBAdapter(nil)
	wolAdapter := adapters.NewWOLAdapter()

	registry := adapters.NewRegistry()
	for _, a := range []adapters.Adapter{
		haAdapter,
		matterAdapter,
		miioAdapter,
		onvifAdapter,
		webosAdapter,
		tizenAdapter,
		castAdapter,
		airplayAdapter,
		localHostAdapter,
		sshAdapter,
		adbAdapter,
		wolAdapter,
	} {
		registry.Register(a)
	}

	engine := actions.NewEngine(actions.Options{
		Config:   cfg,
		Pairing:  pairMgr,
		Store:    st,
		Registry: registry,
	})
	engineRef = engine

	scanner := discovery.NewScanner(st)
	collector := telemetry.NewCollector(engine, nil)
	hub := telemetry.NewHub(collector, engine, telemetryInterval)
	hubRef = hub

	relaySources := make(map[string]stream.SourceConfig)
	for _, dev := range cfg.Devices {
		if dev.StreamSource != "" {
			relaySources[dev.ID] = stream.SourceConfig{StreamURL: dev.StreamSource}
		}
	}
	streamMgr := stream.NewManager(stream.Options{
		Engine:        engine,
		HomeAssistant: haAdapter,
		CaptureInput:  *captureFlag,
		FLVURL:        *flvURLFlag,
		FLVDeviceID:   *flvDeviceFlag,
		RTSPURL:       *rtspURLFlag,
		RTSPDeviceID:  *rtspDevFlag,
		RelaySources:  relaySources,
	})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Rotate the ephemeral pairing code shortly before its TTL expires so the
	// displayed code never silently dies while the bridge runs (T17). Rotation
	// log lines stay masked; the current code is viewable on loopback via
	// GET /api/v1/pair/code or via the operator's --pair-code value.
	go pairMgr.RunCodeRotation(ctx, 30*time.Second, 60*time.Second, func(code string, expiresAt time.Time) {
		log.Printf("Pair Code : rotated to a new ephemeral code (masked %s; valid until %s; view via loopback GET /api/v1/pair/code)",
			maskPairCode(code), expiresAt.UTC().Format(time.RFC3339))
	})

	srv := server.New(server.Dependencies{
		Config:        cfg,
		Store:         st,
		Pairing:       pairMgr,
		Scanner:       scanner,
		Registry:      registry,
		HomeAssistant: haAdapter,
		Matter:        matterAdapter,
		MiIO:          miioAdapter,
		ONVIF:         onvifAdapter,
		WebOS:         webosAdapter,
		Tizen:         tizenAdapter,
		Engine:        engine,
		Collector:     collector,
		Hub:           hub,
		Stream:        streamMgr,
	})

	// Restore any previously paired protocol hubs cleanly on startup
	srv.SyncPersistedHubs()
	go func() {
		creds := st.Credentials()
		if creds.HomeAssistant != nil && creds.HomeAssistant.URL != "" && creds.HomeAssistant.Token != "" {
			haCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
			if devs, err := haAdapter.Configure(haCtx, creds.HomeAssistant.URL, creds.HomeAssistant.Token); err == nil {
				engine.SyncHubDevices("ha", devs)
				for _, d := range devs {
					if d.Kind == "camera" && d.EntityID != "" {
						if stURL, snURL, tok, ok := haAdapter.CameraProxyInfo(d.EntityID); ok {
							_ = streamMgr.RegisterSource(d.ID, stream.SourceConfig{StreamURL: stURL, SnapshotURL: snURL, BearerToken: tok})
						}
					}
				}
				log.Printf("Home Assistant hub reconnected (%d entities)", len(devs))
			} else {
				log.Printf("Home Assistant hub reconnect deferred: %v", err)
			}
			cancel()
		}
		if creds.Matter != nil && creds.Matter.WSURL != "" {
			mCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
			if devs, err := matterAdapter.Configure(mCtx, creds.Matter.WSURL); err == nil {
				engine.SyncHubDevices("matter", devs)
				log.Printf("Matter hub reconnected (%d nodes)", len(devs))
			} else {
				log.Printf("Matter hub reconnect deferred: %v", err)
			}
			cancel()
		}
	}()

	// Initial live LAN discovery sweep + optional periodic refresh
	go func() {
		if !*discoveryFlag {
			return
		}
		res := scanner.Scan(ctx, discovery.ScanOptions{Timeout: 3200 * time.Millisecond, ProbePorts: true})
		engine.SyncDiscoveredDevices(res.Devices)
		hub.BroadcastDiscoveryUpdate(map[string]any{
			"scan_id":    res.ScanID,
			"scanned_at": res.ScannedAt,
			"counts":     res.Counts,
		})
		log.Printf("LAN discovery complete in %dms: %d total (%d LIVE_READY, %d CONFIGURED, %d PAIRING_REQUIRED)",
			res.DurationMS, res.Counts.Total, res.Counts.LiveReady, res.Counts.Configured, res.Counts.PairingRequired)

		if *scanInterval <= 0 {
			return
		}
		ticker := time.NewTicker(*scanInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				r := scanner.Scan(ctx, discovery.ScanOptions{Timeout: 3200 * time.Millisecond, ProbePorts: true})
				engine.SyncDiscoveredDevices(r.Devices)
				hub.BroadcastDiscoveryUpdate(map[string]any{
					"scan_id":    r.ScanID,
					"scanned_at": r.ScannedAt,
					"counts":     r.Counts,
				})
			}
		}
	}()

	go hub.Run(ctx)
	streamMgr.StartRelay(ctx)

	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		log.Fatalf("listen %s failed: %v", listenAddr, err)
	}
	port := extractPort(ln.Addr().String(), 9477)

	if !loopbackOnly {
		log.Printf("!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!")
		log.Printf(" SECURITY WARNING: listening on a non-loopback address %s", ln.Addr().String())
		log.Printf(" The bridge is reachable from the local network; 6-digit pairing codes")
		log.Printf(" and Bearer sessions are the only gate. CORS: %s", corsSummary(cfg.Server.CORSAllowOrigin))
		log.Printf(" Prefer the loopback default with adb/SSH reverse tunnel; expose LAN only")
		log.Printf(" on a trusted network or behind a firewall.")
		log.Printf("!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!")
	}

	var mdnsAdv *mdns.Advertiser
	switch {
	case !*mdnsFlag || !cfg.MDNS.Enabled:
		// mDNS disabled by flag or config.
	case loopbackOnly:
		log.Printf("mDNS       : skipped (listen %s is loopback-only; DNS-SD multicast is LAN-only)", listenAddr)
	default:
		adv, merr := mdns.Start(mdns.ServiceConfig{
			InstanceName: cfg.MDNS.ServiceName,
			ServiceType:  cfg.MDNS.ServiceType,
			Port:         port,
			TXT: []string{
				"version=" + server.ServiceVersion,
				"mode=live",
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
	log.Printf(" NetSight MR — %s v%s (LIVE MULTI-PROTOCOL)", server.ServiceName, server.ServiceVersion)
	log.Printf(" Listen    : http://%s (loopback-only=%v)", ln.Addr().String(), loopbackOnly)
	log.Printf(" State Dir : %s (0600)", st.Dir())
	log.Printf(" mDNS      : %s (advertising=%v)", cfg.MDNS.ServiceType, mdnsAdv != nil)
	log.Printf(" CORS      : %s", corsSummary(cfg.Server.CORSAllowOrigin))
	if pairMgr.FixedCode() {
		log.Printf(" Pair Code : %s (explicit --pair-code; no expiry; masked in logs)", maskPairCode(code))
	} else {
		log.Printf(" Pair Code : %s (valid until %s; auto-rotates before expiry; masked; view via loopback GET /api/v1/pair/code)",
			maskPairCode(code), codeExp.UTC().Format(time.RFC3339))
	}
	log.Printf(" Auto-Pair : loopback 127.0.0.1 / ::1 enabled")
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
		haAdapter.Disconnect()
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
