package cmd_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var binaryPath string

func TestMain(m *testing.M) {
	// Build binary for E2E tests
	dir, _ := os.MkdirTemp("", "nimisto-e2e-*")
	binaryPath = filepath.Join(dir, "nimisto")

	build := exec.Command("go", "build", "-o", binaryPath, "../../cmd/nimisto")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		panic("failed to build binary: " + err.Error())
	}

	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func runCLI(t *testing.T, args ...string) (stdout, stderr string, exitCode int) {
	t.Helper()
	cmd := exec.Command(binaryPath, args...)
	var outBuf, errBuf strings.Builder
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	exitCode = 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			t.Fatalf("failed to run CLI: %v", err)
		}
	}
	return outBuf.String(), errBuf.String(), exitCode
}

func TestE2E_Version(t *testing.T) {
	stdout, _, code := runCLI(t, "version")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if !strings.Contains(stdout, "nimisto version") {
		t.Errorf("expected 'nimisto version' in output, got: %s", stdout)
	}
}

func TestE2E_VersionFlag(t *testing.T) {
	stdout, _, code := runCLI(t, "-V")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if strings.TrimSpace(stdout) == "" {
		t.Error("expected version output, got empty")
	}
}

func TestE2E_UnknownCommand_Exit2(t *testing.T) {
	_, _, code := runCLI(t, "nonexistent")
	if code != 2 {
		t.Errorf("expected exit 2 for unknown command, got %d", code)
	}
}

func TestE2E_MissingArgs_Exit2(t *testing.T) {
	_, _, code := runCLI(t, "zone", "add")
	if code != 2 {
		t.Errorf("expected exit 2 for missing args, got %d", code)
	}
}

func TestE2E_UnknownFlag_Exit2(t *testing.T) {
	_, _, code := runCLI(t, "zone", "list", "--nonexistent")
	if code != 2 {
		t.Errorf("expected exit 2 for unknown flag, got %d", code)
	}
}

// An unknown subcommand of a group is a usage error (exit 2).
func TestE2E_UnknownSubcommand_Exit2(t *testing.T) {
	for _, group := range []string{"zone", "record", "dnssec", "account", "config", "webhook"} {
		_, _, code := runCLI(t, group, "frobnicate")
		if code != 2 {
			t.Errorf("expected exit 2 for unknown %s subcommand, got %d", group, code)
		}
	}
}

// A group with no subcommand prints its help.
func TestE2E_GroupWithoutSubcommand_Exit0(t *testing.T) {
	stdout, _, code := runCLI(t, "zone")
	if code != 0 {
		t.Errorf("expected exit 0 for a bare group command, got %d", code)
	}
	if !strings.Contains(stdout, "Available Commands") {
		t.Errorf("expected the group help on stdout, got %q", stdout)
	}
}

func TestE2E_NoToken_Exit1(t *testing.T) {
	_, stderr, code := runCLI(t, "zone", "list", "--config", "/tmp/nimisto-nonexistent-config.yaml")
	if code != 1 {
		t.Errorf("expected exit 1, got %d", code)
	}
	if !strings.Contains(stderr, "not authenticated") {
		t.Errorf("expected auth error message, got: %s", stderr)
	}
}

// Every installation has its own API, so a token without an address is refused
// before any request is made.
func TestE2E_NoAPIURL_Exit1(t *testing.T) {
	t.Setenv("NIMISTO_API_URL", "")
	t.Setenv("NIMISTO_TOKEN", "")
	config := filepath.Join(t.TempDir(), "config.yaml")

	for _, args := range [][]string{
		{"zone", "list", "--token", "nim_exampletoken"},
		{"auth", "status", "--token", "nim_exampletoken"},
		{"auth", "token", "nim_exampletoken"},
	} {
		_, stderr, code := runCLI(t, append(args, "--config", config)...)
		if code != 1 {
			t.Errorf("%v: expected exit 1, got %d", args, code)
		}
		if !strings.Contains(stderr, "the API URL is not set") {
			t.Errorf("%v: expected the missing API URL in stderr, got: %s", args, stderr)
		}
	}
	if _, err := os.Stat(config); !os.IsNotExist(err) {
		t.Error("a token must not be saved without the API URL it belongs to")
	}
}

// The token and the URL it was checked against are saved as a pair, wherever
// the URL came from.
func TestE2E_AuthTokenSavesTheAPIURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"success","data":{"email":"you@example.com","status":"active"}}`))
	}))
	defer server.Close()

	t.Setenv("NIMISTO_API_URL", server.URL)
	config := filepath.Join(t.TempDir(), "config.yaml")

	_, stderr, code := runCLI(t, "auth", "token", "nim_exampletoken", "--config", config)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d: %s", code, stderr)
	}

	saved, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"api_url: " + server.URL, "token: nim_exampletoken"} {
		if !strings.Contains(string(saved), want) {
			t.Errorf("expected %q in the config file, got:\n%s", want, saved)
		}
	}
}

// The hook's own flags must leave the API token alone: the challenge value once
// went out as the bearer token.
func TestE2E_AcmeHookSendsTheAPIToken(t *testing.T) {
	var auth, body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			raw, _ := io.ReadAll(r.Body)
			body = string(raw)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"status":"success","data":{"id":"r1"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":"success","data":[{"id":"z1","name":"example.com"}]}`))
	}))
	defer server.Close()

	_, stderr, code := runCLI(t, "acme", "hook", "--action", "create", "--domain", "example.com",
		"--validation", "challenge-value", "--token", "nim_exampletoken", "--api-url", server.URL,
		"--config", filepath.Join(t.TempDir(), "config.yaml"))
	if code != 0 {
		t.Fatalf("expected exit 0, got %d: %s", code, stderr)
	}
	if auth != "Bearer nim_exampletoken" {
		t.Errorf("unexpected Authorization header: %q", auth)
	}
	if !strings.Contains(body, "challenge-value") {
		t.Errorf("the record does not carry the challenge value: %s", body)
	}
}

func TestE2E_InvalidTokenFormat(t *testing.T) {
	_, stderr, code := runCLI(t, "auth", "token", "invalid_token")
	if code != 1 {
		t.Errorf("expected exit 1, got %d", code)
	}
	if !strings.Contains(stderr, "nim_") {
		t.Errorf("expected format hint, got: %s", stderr)
	}
}

func TestE2E_TokenTooShort(t *testing.T) {
	_, stderr, code := runCLI(t, "auth", "token", "nim_abc")
	if code != 1 {
		t.Errorf("expected exit 1, got %d", code)
	}
	if !strings.Contains(stderr, "too short") {
		t.Errorf("expected 'too short' error, got: %s", stderr)
	}
}

func TestE2E_Help(t *testing.T) {
	stdout, _, code := runCLI(t, "--help")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	for _, cmd := range []string{"zone", "record", "dnssec", "account", "auth", "apply", "diff", "pull", "version", "completion"} {
		if !strings.Contains(stdout, cmd) {
			t.Errorf("expected %q in help output", cmd)
		}
	}
}

func TestE2E_ZoneHelp(t *testing.T) {
	stdout, _, code := runCLI(t, "zone", "--help")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	for _, sub := range []string{"list", "add", "delete", "info", "export", "import", "ensure", "check"} {
		if !strings.Contains(stdout, sub) {
			t.Errorf("expected %q in zone help", sub)
		}
	}
}

func TestE2E_RecordHelp(t *testing.T) {
	stdout, _, code := runCLI(t, "record", "--help")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	for _, sub := range []string{"list", "add", "update", "delete", "ensure"} {
		if !strings.Contains(stdout, sub) {
			t.Errorf("expected %q in record help", sub)
		}
	}
}

func TestE2E_CompletionBash(t *testing.T) {
	stdout, _, code := runCLI(t, "completion", "bash")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if !strings.Contains(stdout, "bash completion") {
		t.Error("expected bash completion script")
	}
}

func TestE2E_CompletionZsh(t *testing.T) {
	stdout, _, code := runCLI(t, "completion", "zsh")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if !strings.Contains(stdout, "compdef") {
		t.Error("expected zsh completion script")
	}
}

func TestE2E_RecordAddDryRun(t *testing.T) {
	stdout, _, code := runCLI(t, "record", "add", "example.com", "A", "www", "1.2.3.4", "--dry-run", "--config", "/tmp/nimisto-nonexistent.yaml")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if !strings.Contains(stdout, "[dry-run]") {
		t.Errorf("expected dry-run message, got: %s", stdout)
	}
}

func TestE2E_AuthLogoutNonexistentConfig(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")

	stdout, _, code := runCLI(t, "auth", "logout", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if !strings.Contains(stdout, "Token removed") {
		t.Errorf("expected logout message, got: %s", stdout)
	}
}

// --events is checked before any network call.
func TestE2E_WebhookCreateRequiresEvents(t *testing.T) {
	_, stderr, code := runCLI(t, "webhook", "create", "https://example.com/hook", "--config", "/tmp/nimisto-nonexistent.yaml")
	if code != 1 {
		t.Fatalf("expected exit 1, got %d", code)
	}
	if !strings.Contains(stderr, "--events is required") {
		t.Errorf("expected the missing-events error, got: %s", stderr)
	}
}

func TestE2E_WebhookCreateDryRun(t *testing.T) {
	stdout, _, code := runCLI(t, "webhook", "create", "https://example.com/hook", "--events", "zone.created", "--dry-run", "--config", "/tmp/nimisto-nonexistent.yaml")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if !strings.Contains(stdout, "[dry-run]") {
		t.Errorf("expected dry-run message, got: %s", stdout)
	}
}

// An update with nothing to change fails before any network call.
func TestE2E_WebhookUpdateWithoutFieldsFails(t *testing.T) {
	_, stderr, code := runCLI(t, "webhook", "update", "xK9mPq2R", "--config", "/tmp/nimisto-nonexistent.yaml")
	if code != 1 {
		t.Fatalf("expected exit 1, got %d", code)
	}
	if !strings.Contains(stderr, "nothing to update") {
		t.Errorf("expected the nothing-to-update error, got: %s", stderr)
	}
}

func TestE2E_ZoneMoveRequiresTwoArgs(t *testing.T) {
	_, _, code := runCLI(t, "zone", "move", "example.com", "--config", "/tmp/nimisto-nonexistent.yaml")
	if code != 2 {
		t.Errorf("expected exit 2 for a missing NS group, got %d", code)
	}
}

func TestE2E_WebhookAndMoveAppearInHelp(t *testing.T) {
	stdout, _, code := runCLI(t, "--help")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if !strings.Contains(stdout, "webhook") {
		t.Errorf("expected the webhook group in the root help, got: %s", stdout)
	}

	stdout, _, code = runCLI(t, "zone", "--help")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if !strings.Contains(stdout, "move") {
		t.Errorf("expected zone move in the zone help, got: %s", stdout)
	}
}
