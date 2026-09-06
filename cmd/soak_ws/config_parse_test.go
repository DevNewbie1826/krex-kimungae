package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
)

func TestLoadConfigMalformedDuration(t *testing.T) {
	for _, key := range []string{"SOAK_DURATION", "SOAK_FAULT_INTERVAL", "SOAK_FAULT_DURATION", "SOAK_LOG_EVERY"} {
		for _, raw := range []string{"oops", "1", "9223372036854775808ns"} {
			t.Run(key+"/"+raw, func(t *testing.T) {
				clearSoakEnv(t)
				t.Setenv("SOAK_SUMMARY_FILE", "summary.json")
				t.Setenv(key, raw)
				_, err := loadConfig()
				prefix := fmt.Sprintf("invalid duration for %s: %q: ", key, raw)
				if err == nil || !strings.HasPrefix(err.Error(), prefix) || errors.Unwrap(err) == nil {
					t.Fatalf("error = %v; want wrapped duration error with prefix %q", err, prefix)
				}
			})
		}
	}
}

func TestLoadConfigMalformedInt(t *testing.T) {
	for _, key := range []string{"SOAK_PING_INTERVAL_SEC", "SOAK_PING_TIMEOUT_SEC"} {
		for _, tc := range []struct {
			raw  string
			want error
		}{
			{"oops", strconv.ErrSyntax},
			{"1.5", strconv.ErrSyntax},
			{"999999999999999999999999999999", strconv.ErrRange},
		} {
			t.Run(key+"/"+tc.raw, func(t *testing.T) {
				clearSoakEnv(t)
				t.Setenv("SOAK_SUMMARY_FILE", "summary.json")
				t.Setenv(key, tc.raw)
				_, err := loadConfig()
				prefix := fmt.Sprintf("invalid int for %s: %q: ", key, tc.raw)
				if err == nil || !strings.HasPrefix(err.Error(), prefix) || !errors.Is(err, tc.want) {
					t.Fatalf("error = %v; want %v with prefix %q", err, tc.want, prefix)
				}
				var numErr *strconv.NumError
				if !errors.As(err, &numErr) || numErr.Num != tc.raw {
					t.Fatalf("error = %v; want NumError for %q", err, tc.raw)
				}
			})
		}
	}
}

func TestLoadConfigMalformedBool(t *testing.T) {
	clearSoakEnv(t)
	t.Setenv("SOAK_SUMMARY_FILE", "summary.json")
	t.Setenv("SOAK_TLS_INSECURE_SKIP_VERIFY", " yes ")
	_, err := loadConfig()
	const prefix = `invalid bool for SOAK_TLS_INSECURE_SKIP_VERIFY: "yes": `
	if err == nil || !strings.HasPrefix(err.Error(), prefix) || !errors.Is(err, strconv.ErrSyntax) {
		t.Fatalf("error = %v; want wrapped syntax error with prefix %q", err, prefix)
	}
}
