package intellij

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// This platform boundary cannot run in plain JUnit: preparing a preview loads
// VirtualFile and Document through the IDE application. Guard its exception
// routing here, alongside the editor-context threading boundary guard.
func TestCoddyFrontendCompatibilityPackage(t *testing.T) {
	data, err := os.ReadFile("src/main/resources/coddy-ui-compat/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		API int    `json:"api"`
		ID  string `json:"id"`
		UI  struct {
			Entry        string   `json:"entry"`
			CompatStyles []string `json:"compat_styles"`
		} `json:"ui"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.API != 1 || manifest.ID != "foxxycode-intellij" || manifest.UI.Entry != "main.js" || len(manifest.UI.CompatStyles) == 0 {
		t.Fatalf("unexpected compatibility manifest: %+v", manifest)
	}
	mainJS, err := os.ReadFile("src/main/resources/coddy-ui-compat/main.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, needle := range []string{"crypto", "randomUUID", "Object.groupBy", "Map.groupBy", "export function transformCoddyColorMix"} {
		if !strings.Contains(string(mainJS), needle) {
			t.Errorf("frontend compatibility module misses %s", needle)
		}
	}
	if strings.Contains(string(mainJS), "./color_mix.js") {
		t.Fatal("Coddy's extension loader requires a self-contained main.js")
	}
	if !strings.Contains(string(mainJS), "restrictCoddyWorkspaceProjects") {
		t.Fatal("the compatibility module must keep only the current project")
	}
	compatCSS, err := os.ReadFile("src/main/resources/coddy-ui-compat/compat.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, needle := range []string{".appearance-swatch-preview", "width: 100%", "align-self: stretch", "composer-workspace-chip"} {
		if !strings.Contains(string(compatCSS), needle) {
			t.Errorf("legacy CSS misses %s", needle)
		}
	}
	process, err := os.ReadFile("src/main/kotlin/dev/foxxycode/intellij/process/FoxxyCodeProcessManager.kt")
	if err != nil {
		t.Fatal(err)
	}
	launcher, err := os.ReadFile("src/main/kotlin/dev/foxxycode/intellij/process/CoddyDaemonLauncher.kt")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(launcher), "--add-extension") || !strings.Contains(string(process), "supportsFrontendExtensions") {
		t.Fatal("Coddy serve must receive the compatibility package only when it supports frontend extensions")
	}
	gradle, err := os.ReadFile("build.gradle.kts")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gradle), "coddyFrontendExtension") || !strings.Contains(string(gradle), "coddy-ui") {
		t.Fatal("the IntelliJ distribution must bundle the Coddy compatibility ZIP")
	}
}

func TestCoddyFrontendColorMixCompatibility(t *testing.T) {
	cmd := exec.Command("node", "--test", "src/test/js/coddy_color_mix.test.mjs")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Coddy Chromium 104 compatibility tests failed: %v\n%s", err, output)
	}
}

func TestHookPreviewPreservesEncodingFallback(t *testing.T) {
	data, err := os.ReadFile("src/main/kotlin/dev/foxxycode/intellij/diff/FoxxyCodeToolExecutor.kt")
	if err != nil {
		t.Fatal(err)
	}
	src := string(data)
	start := strings.Index(src, "ev = prepareHookPreview(ev)")
	if start < 0 {
		t.Fatal("hook preview boundary missing")
	}
	boundary := strings.SplitN(src[start:], "val path = ev.path.trim()", 2)[0]
	encoding := strings.Index(boundary, "catch (e: EncodingNotSupported)")
	failure := strings.Index(boundary, "catch (e: Throwable)")
	if encoding < 0 || failure < 0 || encoding > failure || !strings.Contains(boundary[encoding:failure], "throw e") {
		t.Fatal("unsupported encoding must reach the outer not_handled handler, not become a handled error")
	}
}
