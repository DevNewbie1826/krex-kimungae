package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/devNewbie1826/krex/pkg/ws"
	"github.com/lxzan/gws"
)

var errInjectedPingFault = errors.New("soak injected ping fault")

type config struct {
	Exchange              string
	URL                   string
	Markets               []string
	Duration              time.Duration
	FaultMode             string
	FaultInterval         time.Duration
	FaultDuration         time.Duration
	PingIntervalSec       int
	PingTimeoutSec        int
	LogEvery              time.Duration
	SummaryFile           string
	ToxiproxyAddr         string
	TLSServerName         string
	TLSInsecureSkipVerify bool
	PingText              string
}

type counters struct {
	messages           atomic.Int64
	errorsTotal        atomic.Int64
	errClosed          atomic.Int64
	errSendQueueFull   atomic.Int64
	errStopped         atomic.Int64
	errEventQueueFull  atomic.Int64
	injectedPingFaults atomic.Int64
	faultWindows       atomic.Int64
	pingTicks          atomic.Int64
}

type summary struct {
	Status      string         `json:"status"`
	Reason      string         `json:"reason"`
	StartedAt   string         `json:"started_at"`
	EndedAt     string         `json:"ended_at"`
	RuntimeSec  int64          `json:"runtime_sec"`
	Config      summaryConfig  `json:"config"`
	Counters    summaryCounter `json:"counters"`
	MessageRate float64        `json:"message_rate_per_sec"`
}

type summaryConfig struct {
	Exchange      string   `json:"exchange"`
	URL           string   `json:"url"`
	Markets       []string `json:"markets"`
	FaultMode     string   `json:"fault_mode"`
	ToxiproxyAddr string   `json:"toxiproxy_addr"`
	TLSServerName string   `json:"tls_server_name"`
	FaultInterval string   `json:"fault_interval"`
	FaultDuration string   `json:"fault_duration"`
	PingInterval  int      `json:"ping_interval_sec"`
	PingTimeout   int      `json:"ping_timeout_sec"`
	Duration      string   `json:"duration"`
	PingText      string   `json:"ping_text"`
}

type summaryCounter struct {
	Messages           int64 `json:"messages"`
	ErrorsTotal        int64 `json:"errors_total"`
	ErrClosed          int64 `json:"err_closed"`
	ErrSendQueueFull   int64 `json:"err_send_queue_full"`
	ErrStopped         int64 `json:"err_stopped"`
	ErrEventQueueFull  int64 `json:"err_event_queue_full"`
	InjectedPingFaults int64 `json:"injected_ping_faults"`
	FaultWindows       int64 `json:"fault_windows"`
	PingTicks          int64 `json:"ping_ticks"`
}

func main() {
	cfg, err := loadConfig()
	if err != nil {
		logJSON("error", "config_invalid", map[string]any{"error": err.Error()})
		os.Exit(1)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var stats counters
	var faultActive atomic.Bool
	var lastMessageUnixNano atomic.Int64
	start := time.Now().UTC()

	handler := func(ev *ws.WrappedEvent) {
		stats.messages.Add(1)
		lastMessageUnixNano.Store(time.Now().UnixNano())
		_ = ev
	}

	errorHook := func(err error) {
		stats.errorsTotal.Add(1)
		switch {
		case errors.Is(err, ws.ErrClosed):
			stats.errClosed.Add(1)
		case errors.Is(err, ws.ErrSendQueueFull):
			stats.errSendQueueFull.Add(1)
		case errors.Is(err, ws.ErrStopped):
			stats.errStopped.Add(1)
		case errors.Is(err, ws.ErrEventQueueFull):
			stats.errEventQueueFull.Add(1)
		case errors.Is(err, errInjectedPingFault):
			stats.injectedPingFaults.Add(1)
		}
		logJSON("warn", "ws_error", map[string]any{"error": err.Error()})
	}

	pingHook := func(conn *gws.Conn) error {
		stats.pingTicks.Add(1)
		if cfg.FaultMode == "ping_error" && faultActive.Load() {
			return errInjectedPingFault
		}
		if cfg.PingText != "" {
			if err := conn.WriteMessage(gws.OpcodeText, []byte(cfg.PingText)); err != nil {
				return err
			}
		}
		return nil
	}

	client := ws.NewBaseWsClient(
		cfg.URL,
		ws.WithPingInterval(cfg.PingIntervalSec),
		ws.WithPingTimeout(cfg.PingTimeoutSec),
		ws.WithHandlerFunc(handler),
		ws.WithErrorFunc(errorHook),
		ws.WithPingFunc(pingHook),
		ws.WithClientOptionMutator(buildClientOptionMutator(cfg)),
	)

	if err := client.Connect(); err != nil {
		logJSON("error", "connect_failed", map[string]any{"error": err.Error()})
		os.Exit(1)
	}

	payload, err := buildSubscribePayload(cfg.Markets)
	if err != nil {
		logJSON("error", "payload_build_failed", map[string]any{"error": err.Error()})
		_ = client.Disconnect()
		os.Exit(1)
	}

	if err := client.Subscribe(payload); err != nil {
		logJSON("error", "subscribe_failed", map[string]any{"error": err.Error()})
		_ = client.Disconnect()
		os.Exit(1)
	}

	logJSON("info", "soak_started", map[string]any{
		"exchange": cfg.Exchange,
		"url":      cfg.URL,
		"markets":  cfg.Markets,
		"duration": cfg.Duration.String(),
		"fault":    cfg.FaultMode,
	})

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	if cfg.FaultMode == "ping_error" {
		go runFaultInjector(ctx, &stats, &faultActive, cfg)
	}

	statusTicker := time.NewTicker(cfg.LogEvery)
	defer statusTicker.Stop()

	durationTimer := time.NewTimer(cfg.Duration)
	defer durationTimer.Stop()

	reason := "duration_elapsed"
	loop := true
	for loop {
		select {
		case sig := <-sigCh:
			reason = "signal_" + sig.String()
			loop = false
		case <-durationTimer.C:
			reason = "duration_elapsed"
			loop = false
		case <-statusTicker.C:
			lastNs := lastMessageUnixNano.Load()
			idleSec := int64(-1)
			if lastNs > 0 {
				idleSec = int64(time.Since(time.Unix(0, lastNs)).Seconds())
			}
			logJSON("info", "soak_status", map[string]any{
				"messages":             stats.messages.Load(),
				"errors_total":         stats.errorsTotal.Load(),
				"err_closed":           stats.errClosed.Load(),
				"err_send_queue_full":  stats.errSendQueueFull.Load(),
				"err_stopped":          stats.errStopped.Load(),
				"err_event_queue_full": stats.errEventQueueFull.Load(),
				"fault_windows":        stats.faultWindows.Load(),
				"injected_ping_faults": stats.injectedPingFaults.Load(),
				"idle_seconds":         idleSec,
			})
		}
	}

	cancel()
	_ = client.Disconnect()

	end := time.Now().UTC()
	runtimeSec := int64(end.Sub(start).Seconds())
	if runtimeSec <= 0 {
		runtimeSec = 1
	}

	s := summary{
		Status:     "completed",
		Reason:     reason,
		StartedAt:  start.Format(time.RFC3339),
		EndedAt:    end.Format(time.RFC3339),
		RuntimeSec: runtimeSec,
		Config: summaryConfig{
			Exchange:      cfg.Exchange,
			URL:           cfg.URL,
			Markets:       cfg.Markets,
			FaultMode:     cfg.FaultMode,
			ToxiproxyAddr: cfg.ToxiproxyAddr,
			TLSServerName: cfg.TLSServerName,
			FaultInterval: cfg.FaultInterval.String(),
			FaultDuration: cfg.FaultDuration.String(),
			PingInterval:  cfg.PingIntervalSec,
			PingTimeout:   cfg.PingTimeoutSec,
			Duration:      cfg.Duration.String(),
			PingText:      cfg.PingText,
		},
		Counters: summaryCounter{
			Messages:           stats.messages.Load(),
			ErrorsTotal:        stats.errorsTotal.Load(),
			ErrClosed:          stats.errClosed.Load(),
			ErrSendQueueFull:   stats.errSendQueueFull.Load(),
			ErrStopped:         stats.errStopped.Load(),
			ErrEventQueueFull:  stats.errEventQueueFull.Load(),
			InjectedPingFaults: stats.injectedPingFaults.Load(),
			FaultWindows:       stats.faultWindows.Load(),
			PingTicks:          stats.pingTicks.Load(),
		},
		MessageRate: float64(stats.messages.Load()) / float64(runtimeSec),
	}

	if err := writeSummary(cfg.SummaryFile, s); err != nil {
		logJSON("error", "summary_write_failed", map[string]any{"error": err.Error(), "path": cfg.SummaryFile})
		os.Exit(1)
	}

	logJSON("info", "soak_finished", map[string]any{
		"reason":               reason,
		"runtime_sec":          s.RuntimeSec,
		"messages":             s.Counters.Messages,
		"errors_total":         s.Counters.ErrorsTotal,
		"message_rate_per_sec": s.MessageRate,
		"summary_file":         cfg.SummaryFile,
	})
}

func runFaultInjector(ctx context.Context, stats *counters, faultActive *atomic.Bool, cfg config) {
	ticker := time.NewTicker(cfg.FaultInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			faultActive.Store(false)
			return
		case <-ticker.C:
			stats.faultWindows.Add(1)
			faultActive.Store(true)
			logJSON("warn", "fault_window_start", map[string]any{
				"mode":     cfg.FaultMode,
				"duration": cfg.FaultDuration.String(),
			})

			timer := time.NewTimer(cfg.FaultDuration)
			select {
			case <-ctx.Done():
				faultActive.Store(false)
				if !timer.Stop() {
					<-timer.C
				}
				return
			case <-timer.C:
				faultActive.Store(false)
				logJSON("warn", "fault_window_end", map[string]any{"mode": cfg.FaultMode})
			}
		}
	}
}

func loadConfig() (config, error) {
	cfg := config{}
	cfg.Exchange = strings.ToLower(strings.TrimSpace(getEnv("SOAK_EXCHANGE", "upbit")))
	cfg.FaultMode = strings.ToLower(strings.TrimSpace(getEnv("SOAK_FAULT_MODE", "ping_error")))
	if cfg.FaultMode == "" {
		cfg.FaultMode = "ping_error"
	}

	var err error
	cfg.Duration, err = parseDuration("SOAK_DURATION", getEnv("SOAK_DURATION", "8h"))
	if err != nil {
		return cfg, err
	}
	cfg.FaultInterval, err = parseDuration("SOAK_FAULT_INTERVAL", getEnv("SOAK_FAULT_INTERVAL", "5m"))
	if err != nil {
		return cfg, err
	}
	cfg.FaultDuration, err = parseDuration("SOAK_FAULT_DURATION", getEnv("SOAK_FAULT_DURATION", "20s"))
	if err != nil {
		return cfg, err
	}
	cfg.LogEvery, err = parseDuration("SOAK_LOG_EVERY", getEnv("SOAK_LOG_EVERY", "30s"))
	if err != nil {
		return cfg, err
	}

	cfg.PingIntervalSec, err = parseInt("SOAK_PING_INTERVAL_SEC", getEnv("SOAK_PING_INTERVAL_SEC", "10"))
	if err != nil {
		return cfg, err
	}
	cfg.PingTimeoutSec, err = parseInt("SOAK_PING_TIMEOUT_SEC", getEnv("SOAK_PING_TIMEOUT_SEC", "45"))
	if err != nil {
		return cfg, err
	}

	urlOverride := strings.TrimSpace(os.Getenv("SOAK_URL"))
	if urlOverride != "" {
		cfg.URL = urlOverride
	} else {
		switch cfg.Exchange {
		case "upbit":
			cfg.URL = "wss://api.upbit.com/websocket/v1"
		case "bithumb":
			cfg.URL = "wss://ws-api.bithumb.com/websocket/v1"
		default:
			return cfg, fmt.Errorf("unsupported SOAK_EXCHANGE: %s", cfg.Exchange)
		}
	}

	cfg.Markets = splitCSV(getEnv("SOAK_MARKETS", "KRW-BTC,KRW-ETH"))
	if len(cfg.Markets) == 0 {
		cfg.Markets = []string{"KRW-BTC"}
	}

	cfg.SummaryFile = strings.TrimSpace(getEnv("SOAK_SUMMARY_FILE", ""))
	if cfg.SummaryFile == "" {
		return cfg, errors.New("SOAK_SUMMARY_FILE is required")
	}

	cfg.ToxiproxyAddr = strings.TrimSpace(getEnv("SOAK_TOXIPROXY_ADDR", ""))
	cfg.TLSServerName = strings.TrimSpace(getEnv("SOAK_TLS_SERVER_NAME", ""))
	cfg.PingText = getEnv("SOAK_PING_TEXT", "")
	tlsInsecureRaw := strings.TrimSpace(getEnv("SOAK_TLS_INSECURE_SKIP_VERIFY", "false"))
	parsedBool, err := strconv.ParseBool(tlsInsecureRaw)
	if err != nil {
		return cfg, fmt.Errorf("invalid bool for SOAK_TLS_INSECURE_SKIP_VERIFY: %q: %w", tlsInsecureRaw, err)
	}
	cfg.TLSInsecureSkipVerify = parsedBool

	if cfg.Duration <= 0 {
		return cfg, errors.New("SOAK_DURATION must be > 0")
	}
	if cfg.FaultInterval <= 0 {
		return cfg, errors.New("SOAK_FAULT_INTERVAL must be > 0")
	}
	if cfg.FaultDuration <= 0 {
		return cfg, errors.New("SOAK_FAULT_DURATION must be > 0")
	}
	if cfg.FaultDuration >= cfg.FaultInterval {
		return cfg, errors.New("SOAK_FAULT_DURATION must be < SOAK_FAULT_INTERVAL")
	}
	if cfg.LogEvery <= 0 {
		return cfg, errors.New("SOAK_LOG_EVERY must be > 0")
	}

	if cfg.PingIntervalSec <= 0 || cfg.PingTimeoutSec <= 0 {
		return cfg, errors.New("SOAK_PING_INTERVAL_SEC and SOAK_PING_TIMEOUT_SEC must be > 0")
	}

	if cfg.FaultMode != "none" && cfg.FaultMode != "ping_error" && cfg.FaultMode != "toxiproxy" {
		return cfg, fmt.Errorf("unsupported SOAK_FAULT_MODE: %s", cfg.FaultMode)
	}

	if cfg.FaultMode == "toxiproxy" {
		if cfg.ToxiproxyAddr == "" {
			return cfg, errors.New("SOAK_TOXIPROXY_ADDR is required when SOAK_FAULT_MODE=toxiproxy")
		}
		if cfg.TLSServerName == "" {
			parsedURL, parseErr := url.Parse(cfg.URL)
			if parseErr != nil {
				return cfg, fmt.Errorf("parse SOAK_URL failed: %w", parseErr)
			}
			cfg.TLSServerName = parsedURL.Hostname()
		}
	}

	return cfg, nil
}

type staticDialer struct {
	addr string
}

func (d *staticDialer) Dial(network, _ string) (net.Conn, error) {
	nd := net.Dialer{Timeout: 10 * time.Second}
	return nd.Dial(network, d.addr)
}

func buildClientOptionMutator(cfg config) func(*gws.ClientOption) {
	if cfg.FaultMode != "toxiproxy" {
		return nil
	}

	return func(option *gws.ClientOption) {
		option.NewDialer = func() (gws.Dialer, error) {
			return &staticDialer{addr: cfg.ToxiproxyAddr}, nil
		}

		if option.TlsConfig == nil {
			option.TlsConfig = &tls.Config{}
		}
		option.TlsConfig.ServerName = cfg.TLSServerName
		option.TlsConfig.InsecureSkipVerify = cfg.TLSInsecureSkipVerify
	}
}

func buildSubscribePayload(markets []string) ([]byte, error) {
	ticket := fmt.Sprintf("soak-%d", time.Now().UnixNano())
	payload := []map[string]any{
		{"ticket": ticket},
		{"type": "ticker", "codes": markets},
	}
	return json.Marshal(payload)
}

func writeSummary(path string, s summary) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func logJSON(level, event string, fields map[string]any) {
	line := map[string]any{
		"ts":    time.Now().UTC().Format(time.RFC3339Nano),
		"level": level,
		"event": event,
	}
	for k, v := range fields {
		line[k] = v
	}
	b, err := json.Marshal(line)
	if err != nil {
		fmt.Printf("{\"ts\":%q,\"level\":\"error\",\"event\":\"log_marshal_failed\",\"error\":%q}\n", time.Now().UTC().Format(time.RFC3339Nano), err.Error())
		return
	}
	fmt.Println(string(b))
}

func getEnv(key, fallback string) string {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	return v
}

func parseDuration(name, raw string) (time.Duration, error) {
	d, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil {
		return 0, fmt.Errorf("invalid duration for %s: %q: %w", name, raw, err)
	}
	return d, nil
}

func parseInt(name, raw string) (int, error) {
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0, fmt.Errorf("invalid int for %s: %q: %w", name, raw, err)
	}
	return v, nil
}

func splitCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
