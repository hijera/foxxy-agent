package update

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

const releaseBinariesWorkflow = "release-binaries.yaml"

// Run the actual publishing step and read its output with the updater.
func TestReleaseChecksumsKeepBothWindowsZIPsAndAddMSI(t *testing.T) {
	bash := requireGitBash(t)
	if runtime.GOOS != "windows" {
		if _, err := exec.LookPath("sha256sum"); err != nil {
			t.Skip("the release runner uses GNU sha256sum")
		}
	}
	script := workflowStepRun(t, releaseBinariesWorkflow, "Generate release checksums")
	const (
		cli     = "foxxycode_1.2.3_windows_amd64.zip"
		desktop = "foxxycode-desktop_1.2.3_windows_amd64.zip"
		msi     = "foxxycode-desktop_1.2.3_windows_amd64.msi"
	)
	for _, tc := range []struct {
		name, missing string
		legacy        bool
	}{
		{name: "complete"},
		{name: "tag before MSI support", missing: msi, legacy: true},
		{name: "missing installer", missing: msi},
		{name: "missing CLI ZIP", missing: cli},
		{name: "missing desktop ZIP", missing: desktop},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			dist := filepath.Join(dir, "dist")
			if err := os.Mkdir(dist, 0o755); err != nil {
				t.Fatal(err)
			}
			assets := []string{cli, desktop, msi, "foxxycode_1.2.3_linux_amd64.tar.gz",
				"foxxycode_1.2.3_linux_amd64.deb", "foxxycode_1.2.3_linux_amd64.rpm"}
			assets = slices.DeleteFunc(assets, func(name string) bool { return name == tc.missing })
			for _, name := range assets {
				if err := os.WriteFile(filepath.Join(dist, name), []byte(name), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command(bash, "-c", script)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "VERSION=1.2.3", fmt.Sprintf("WITH_MSI=%t", !tc.legacy))
			out, err := cmd.CombinedOutput()
			if tc.missing != "" && !tc.legacy {
				if err == nil {
					t.Fatalf("release allowed without %s", tc.missing)
				}
				return
			}
			if err != nil {
				t.Fatalf("checksums: %v\n%s", err, out)
			}
			sums, err := os.ReadFile(filepath.Join(dist, checksumAssetName))
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range assets {
				got, err := findChecksum(string(sums), name)
				if err != nil || got != fmt.Sprintf("%x", sha256.Sum256([]byte(name))) {
					t.Errorf("checksum of %s = %q, err = %v", name, got, err)
				}
			}
		})
	}
}
