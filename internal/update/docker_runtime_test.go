// Tests that the image's runtime defaults stay where the documentation and Compose put them.
//
// The scratch image ran as root with no HEALTHCHECK for as long as it shipped, and nothing in
// the repository noticed: no image is built before a release, so the first reports were the
// code scanning alerts (Trivy DS-0002 and DS-0026), not a test. The unprivileged uid and gid
// are one decision held by four places - the Dockerfile, both Compose files and
// docs/getting-started/docker.md (The container user) - so a change to one has to move the
// others in the same change. This test holds the Dockerfile and Compose together and keeps the
// health probe in the exec form a scratch image needs.
package update

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// dockerRuntimeUser is the unprivileged user of the image, as the documentation states it: the
// first user of a Linux desktop, so the folders Compose mounts from the current directory stay
// writable for the operator and for the container alike. Compose defaults FOXXYCODE_UID /
// FOXXYCODE_GID to the same pair.
const dockerRuntimeUser = "1000:1000"

func TestDockerRuntimeDefaults(t *testing.T) {
	t.Parallel()

	dockerfile := filepath.Join(dockerRepoRoot, "Dockerfile")
	raw, err := os.ReadFile(dockerfile)
	if err != nil {
		t.Fatalf("read %s: %v", dockerfile, err)
	}
	base, user, healthcheck := finalStage(string(raw))

	if base == "" {
		t.Fatal("the Dockerfile declares no stage; this test no longer knows what the image runs")
	}
	if base != "scratch" {
		t.Errorf("the final stage is built on %q, want scratch: the minimal image is what the documentation describes, and the probe check below only holds where there is no shell", base)
	}
	if user == "" {
		t.Fatal("the final stage of the Dockerfile declares no USER, so the image runs as root")
	}
	for _, field := range strings.FieldsFunc(user+":", func(r rune) bool { return r == ':' }) {
		if field == "root" || field == "0" {
			t.Errorf("the runtime user is %q, want an unprivileged one: the image must never run as root", user)
		}
	}
	if user != dockerRuntimeUser {
		t.Errorf("the runtime user is %q, want %q; the uid and gid are one decision carried by the Dockerfile, both Compose files and docs/getting-started/docker.md (The container user), so move them together, and keep the user unprivileged either way", user, dockerRuntimeUser)
	}
	for name, defaultUser := range composeUserDefaults(t) {
		if defaultUser != "" && defaultUser != user {
			t.Errorf("%s defaults its service to %q while the image runs as %q; an operator who sets neither FOXXYCODE_UID nor FOXXYCODE_GID gets a container user that the mounted folders and the image disagree about", name, defaultUser, user)
		}
	}

	if healthcheck == "" {
		t.Fatal("the final stage of the Dockerfile declares no HEALTHCHECK, so nothing notices an image whose binary does not start")
	}
	_, probe, ok := strings.Cut(healthcheck, "CMD ")
	if !ok || !strings.HasPrefix(strings.TrimSpace(probe), "[") {
		t.Fatalf("the HEALTHCHECK probe %q is not in exec form (CMD [\"...\"]): a scratch image has no shell to run a shell-form probe", healthcheck)
	}
	var command []string
	if err := json.Unmarshal([]byte(strings.TrimSpace(probe)), &command); err != nil {
		t.Fatalf("the HEALTHCHECK probe %q is not a JSON array: %v", probe, err)
	}
	if !slices.Equal(command, []string{"/bin/foxxycode", "--version"}) {
		t.Errorf("the HEALTHCHECK probe is %v, want [\"/bin/foxxycode\", \"--version\"]: the probe has to answer in every mode the image can run, including ones without an HTTP listener", command)
	}
}

// finalStage returns the base image, USER and HEALTHCHECK of the Dockerfile's last stage - the
// one a plain `docker run` executes. dockerInstructions joins continuation lines and drops
// comments, so a directive written over several lines still reads whole.
func finalStage(dockerfile string) (base, user, healthcheck string) {
	seen := false
	for _, instruction := range dockerInstructions(dockerfile) {
		verb, rest, _ := strings.Cut(instruction, " ")
		switch strings.ToUpper(verb) {
		case "FROM":
			if fields := strings.Fields(rest); len(fields) > 0 {
				base = fields[0]
			}
			seen = true
			user, healthcheck = "", ""
		case "USER":
			if seen {
				user = strings.TrimSpace(rest)
			}
		case "HEALTHCHECK":
			if seen {
				healthcheck = strings.TrimSpace(rest)
			}
		}
	}
	return base, user, healthcheck
}

// composeUserDefaults reads the `user:` line of each compose file the repository ships and
// reduces its variable expansion to the default it names:
// "${FOXXYCODE_UID:-1000}:${FOXXYCODE_GID:-1000}" reads as "1000:1000". A compose file with no
// `user:` line is absent from the result.
func composeUserDefaults(t *testing.T) map[string]string {
	t.Helper()
	defaults := map[string]string{}
	for _, name := range []string{"docker-compose.yml", "docker-compose.dev.yml"} {
		composePath := filepath.Join(dockerRepoRoot, name)
		raw, err := os.ReadFile(composePath)
		if err != nil {
			if name != "docker-compose.yml" && os.IsNotExist(err) {
				continue
			}
			t.Fatalf("read %s: %v", composePath, err)
		}
		for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			value, ok := strings.CutPrefix(trimmed, "user:")
			if !ok {
				continue
			}
			value = strings.Trim(strings.TrimSpace(value), `"'`)
			defaults[name] = composeExpansion.ReplaceAllString(value, "$1")
			break
		}
	}
	return defaults
}

// composeExpansion reduces one compose variable expansion to its default: "${V:-x}" and
// "${V-x}" read as "x".
var composeExpansion = regexp.MustCompile(`\$\{[^:}]*:?-([^}]*)\}`)
