package main

import "testing"

func TestLoadConfigValidation(t *testing.T) {
	for _, tc := range []struct {
		name, key, value, want string
	}{
		{"summary missing", "SOAK_SUMMARY_FILE", "", "SOAK_SUMMARY_FILE is required"},
		{"summary whitespace", "SOAK_SUMMARY_FILE", " \t ", "SOAK_SUMMARY_FILE is required"},
		{"exchange", "SOAK_EXCHANGE", " OTHER ", "unsupported SOAK_EXCHANGE: other"},
		{"duration zero", "SOAK_DURATION", "0s", "SOAK_DURATION must be > 0"},
		{"duration negative", "SOAK_DURATION", "-1ns", "SOAK_DURATION must be > 0"},
		{"interval zero", "SOAK_FAULT_INTERVAL", "0s", "SOAK_FAULT_INTERVAL must be > 0"},
		{"interval negative", "SOAK_FAULT_INTERVAL", "-1ns", "SOAK_FAULT_INTERVAL must be > 0"},
		{"fault zero", "SOAK_FAULT_DURATION", "0s", "SOAK_FAULT_DURATION must be > 0"},
		{"fault negative", "SOAK_FAULT_DURATION", "-1ns", "SOAK_FAULT_DURATION must be > 0"},
		{"fault equals interval", "SOAK_FAULT_DURATION", "5m", "SOAK_FAULT_DURATION must be < SOAK_FAULT_INTERVAL"},
		{"fault exceeds interval", "SOAK_FAULT_DURATION", "5m1ns", "SOAK_FAULT_DURATION must be < SOAK_FAULT_INTERVAL"},
		{"logging zero", "SOAK_LOG_EVERY", "0s", "SOAK_LOG_EVERY must be > 0"},
		{"logging negative", "SOAK_LOG_EVERY", "-1ns", "SOAK_LOG_EVERY must be > 0"},
		{"ping interval zero", "SOAK_PING_INTERVAL_SEC", "0", "SOAK_PING_INTERVAL_SEC and SOAK_PING_TIMEOUT_SEC must be > 0"},
		{"ping interval negative", "SOAK_PING_INTERVAL_SEC", "-1", "SOAK_PING_INTERVAL_SEC and SOAK_PING_TIMEOUT_SEC must be > 0"},
		{"ping timeout zero", "SOAK_PING_TIMEOUT_SEC", "0", "SOAK_PING_INTERVAL_SEC and SOAK_PING_TIMEOUT_SEC must be > 0"},
		{"ping timeout negative", "SOAK_PING_TIMEOUT_SEC", "-1", "SOAK_PING_INTERVAL_SEC and SOAK_PING_TIMEOUT_SEC must be > 0"},
		{"fault mode", "SOAK_FAULT_MODE", " BAD ", "unsupported SOAK_FAULT_MODE: bad"},
		{"proxy address missing", "SOAK_FAULT_MODE", "toxiproxy", "SOAK_TOXIPROXY_ADDR is required when SOAK_FAULT_MODE=toxiproxy"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearSoakEnv(t)
			t.Setenv("SOAK_SUMMARY_FILE", "summary.json")
			t.Setenv(tc.key, tc.value)
			_, err := loadConfig()
			if err == nil || err.Error() != tc.want {
				t.Fatalf("error = %v; want %q", err, tc.want)
			}
		})
	}
}

func TestLoadConfigToxiproxy(t *testing.T) {
	for _, tc := range []struct {
		name, url, serverName, wantServerName, wantError string
	}{
		{"default host", "", "", "api.upbit.com", ""},
		{"override host without port", "wss://example.invalid:8443/feed", "", "example.invalid", ""},
		{"IPv6 host", "wss://[::1]:8443/feed", "", "::1", ""},
		{"explicit TLS name", "wss://127.0.0.1:8443/feed", " custom.invalid ", "custom.invalid", ""},
		{"malformed URL", "://bad", "", "", `parse SOAK_URL failed: parse "://bad": missing protocol scheme`},
		{"explicit TLS name bypasses parsing", "://bad", "custom.invalid", "custom.invalid", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearSoakEnv(t)
			t.Setenv("SOAK_SUMMARY_FILE", "summary.json")
			t.Setenv("SOAK_FAULT_MODE", " TOXIPROXY ")
			t.Setenv("SOAK_TOXIPROXY_ADDR", " 127.0.0.1:1 ")
			t.Setenv("SOAK_URL", tc.url)
			t.Setenv("SOAK_TLS_SERVER_NAME", tc.serverName)
			cfg, err := loadConfig()
			if tc.wantError != "" {
				if err == nil || err.Error() != tc.wantError {
					t.Fatalf("error = %v; want %q", err, tc.wantError)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if cfg.TLSServerName != tc.wantServerName || cfg.ToxiproxyAddr != "127.0.0.1:1" || cfg.FaultMode != "toxiproxy" {
				t.Fatalf("unexpected proxy config: %#v", cfg)
			}
		})
	}
}
