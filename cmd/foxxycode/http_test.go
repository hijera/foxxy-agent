//go:build http

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hijera/foxxycode-agent/external/httpserver"
)

func TestHTTPDryRunWarnsAboutOpenCORS(t *testing.T) {
	prevOut := configTestOutput
	t.Cleanup(func() { configTestOutput = prevOut })
	for _, tc := range []struct {
		name, extraConfig, token, dotenv string
		warn                             bool
	}{
		{name: "open", warn: true},
		{name: "bearer flag", token: "test-token"},
		{name: "bearer in config", extraConfig: "  auth_token: test-token\n"},
		{name: "bearer in dotenv", dotenv: httpserver.TokenEnvVar + "=test-token\n"},
		{name: "account in dotenv", extraConfig: "  login:\n    enable: true\n", dotenv: httpserver.LoginUserEnvVar + "=test-user\n" + httpserver.LoginPasswordEnvVar + "=test-password\n"},
		{name: "insecure by choice", extraConfig: "  allow_insecure: true\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(httpserver.TokenEnvVar, "")
			t.Setenv(httpserver.LoginUserEnvVar, "")
			t.Setenv(httpserver.LoginPasswordEnvVar, "")
			home := t.TempDir()
			if tc.dotenv != "" {
				for _, key := range []string{httpserver.TokenEnvVar, httpserver.LoginUserEnvVar, httpserver.LoginPasswordEnvVar} {
					if err := os.Unsetenv(key); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(filepath.Join(home, ".env"), []byte(tc.dotenv), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			cfgPath := filepath.Join(home, "config.yaml")
			body := "httpserver:\n  cors:\n    enable: true\n    allow_loopback: true\n" + tc.extraConfig
			if err := os.WriteFile(cfgPath, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			var report bytes.Buffer
			args := []string{"--dry-run", "--home", home, "--cwd", home, "--config", cfgPath, "-H", "127.0.0.1", "-P", "0", "--auth-token", tc.token}
			configTestOutput = &report
			if err := runHTTP(args); err != nil {
				t.Fatalf("http --dry-run: %v\n%s", err, report.String())
			}
			if got := strings.Contains(report.String(), "CORS admits"); got != tc.warn {
				t.Fatalf("CORS warning present = %t, want %t\n%s", got, tc.warn, report.String())
			}
		})
	}
}
