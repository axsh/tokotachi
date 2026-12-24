package integration_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func catalogScriptsRoot() string {
	return filepath.Join(projectRoot(), "catalog", "originals", "axsh", "go-standard-project", "base", "scripts")
}

func catalogCodeContentRoot() string {
	return filepath.Join(projectRoot(), "catalog", "originals", "axsh", "go-standard-project", "base", "prompts", "manifest", "code_content")
}

func requirePwsh(t *testing.T) string {
	t.Helper()
	path, err := exec.LookPath("pwsh")
	if err != nil {
		t.Fatalf("pwsh (PowerShell 7+) is required for PowerShell parity tests: %v", err)
	}
	return path
}

func runPwsh(t *testing.T, scriptAbs string, env []string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	pwsh := requirePwsh(t)
	cmdArgs := append([]string{"-NoProfile", "-File", scriptAbs}, args...)
	cmd := exec.Command(pwsh, cmdArgs...)
	cmd.Dir = projectRoot()
	if env != nil {
		cmd.Env = env
	}
	var outBuf, errBuf strings.Builder
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code = 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("pwsh run failed: %v\nstderr=%s", err, errBuf.String())
		}
	}
	return outBuf.String(), errBuf.String(), code
}

func runPwshInDir(t *testing.T, dir, scriptAbs string, env []string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	pwsh := requirePwsh(t)
	cmdArgs := append([]string{"-NoProfile", "-File", scriptAbs}, args...)
	cmd := exec.Command(pwsh, cmdArgs...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = env
	}
	var outBuf, errBuf strings.Builder
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code = 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("pwsh run failed: %v\nstderr=%s", err, errBuf.String())
		}
	}
	return outBuf.String(), errBuf.String(), code
}

func TestCatalogP0PowerShellScriptsExist(t *testing.T) {
	base := catalogScriptsRoot()
	rels := []string{
		"utils/show_current_status.ps1",
		"process/build.ps1",
		"process/integration_test.ps1",
		"code/_resolve_tool.ps1",
		"code/agent/record.ps1",
		"code/agent/intake.ps1",
		"code/agent/knowledge.ps1",
		"code/prompt/compile.ps1",
		"code/prompt/deploy.ps1",
		"code/prompt/update.ps1",
	}
	for _, rel := range rels {
		path := filepath.Join(base, filepath.FromSlash(rel))
		if _, err := os.Stat(path); err != nil {
			t.Errorf("missing catalog P0 script %s: %v", rel, err)
		}
	}
}

func TestPreferPowershellRuleIsOptIn(t *testing.T) {
	path := filepath.Join(catalogCodeContentRoot(), "policies", "prefer-powershell-scripts.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read prefer-powershell-scripts.md: %v", err)
	}
	text := string(data)
	if !strings.Contains(text, "prefer-powershell") {
		t.Fatalf("policy must include prefer-powershell tag")
	}
	if strings.Contains(text, "baseline") {
		// Allow mention in prose about enabling alongside baseline, but tags array must not list baseline.
		front := text
		if i := strings.Index(text, "\n---\n"); i >= 0 {
			front = text[:i]
		}
		if strings.Contains(front, "- baseline") || strings.Contains(front, "tags:\n  - baseline") {
			t.Fatalf("opt-in policy frontmatter must not include baseline tag:\n%s", front)
		}
	}
	if !strings.Contains(text, "pwsh -File") {
		t.Fatalf("policy must mention pwsh -File")
	}
	if !strings.Contains(text, "PowerShell 7+") {
		t.Fatalf("policy must require PowerShell 7+ (pwsh)")
	}
	if !strings.Contains(text, "5.1") || !strings.Contains(text, "対象外") {
		t.Fatalf("policy must state Windows PowerShell 5.1 is out of scope")
	}
	if !strings.Contains(text, ".ps1") || !strings.Contains(text, ".sh") {
		t.Fatalf("policy must describe .ps1 preference over .sh")
	}
	lower := strings.ToLower(text)
	if !strings.Contains(lower, "優先") && !strings.Contains(lower, "prefer") {
		t.Fatalf("policy must state preference for .ps1 when .sh is written")
	}
}

func TestDefaultProceduresKeepShPaths(t *testing.T) {
	path := filepath.Join(catalogCodeContentRoot(), "procedures", "create-specification.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read create-specification.md: %v", err)
	}
	text := string(data)
	if !strings.Contains(text, "show_current_status.sh") {
		t.Fatalf("create-specification must keep show_current_status.sh default")
	}
	forbidden := []string{
		"Windows では `.ps1`",
		"Windowsでは `.ps1`",
		"Windows では.ps1",
		"ホスト OS を判定",
		"ホストOSを判定",
	}
	for _, f := range forbidden {
		if strings.Contains(text, f) {
			t.Fatalf("create-specification must not contain OS auto-branch wording %q", f)
		}
	}
}

func TestResolveToolPs1PrefersExeOnWindows(t *testing.T) {
	path := filepath.Join(catalogScriptsRoot(), "code", "_resolve_tool.ps1")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read _resolve_tool.ps1: %v", err)
	}
	text := string(data)
	exeIdx := strings.Index(text, `bin/tt.exe`)
	plainIdx := strings.Index(text, `"bin/tt"`)
	if exeIdx < 0 || plainIdx < 0 {
		t.Fatalf("expected both bin/tt.exe and bin/tt candidates in _resolve_tool.ps1")
	}
	// Windows branch lists tt.exe before extensionless tt.
	winMarker := strings.Index(text, "$onWindows")
	if winMarker < 0 {
		t.Fatalf("_resolve_tool.ps1 must detect Windows via $onWindows")
	}
	winSection := text[winMarker:]
	exeInWin := strings.Index(winSection, `bin/tt.exe`)
	plainInWin := strings.Index(winSection, `"bin/tt"`)
	if exeInWin < 0 || plainInWin < 0 || exeInWin > plainInWin {
		t.Fatalf("Windows candidate order must prefer bin/tt.exe before bin/tt")
	}
}

func TestPwshResolveToolSkipWithoutTt(t *testing.T) {
	requirePwsh(t)
	tmp := t.TempDir()
	codeDir := filepath.Join(tmp, "scripts", "code")
	agentDir := filepath.Join(codeDir, "agent")
	if err := os.MkdirAll(agentDir, 0o755); err != nil {
		t.Fatal(err)
	}
	srcResolve := filepath.Join(catalogScriptsRoot(), "code", "_resolve_tool.ps1")
	srcRecord := filepath.Join(catalogScriptsRoot(), "code", "agent", "record.ps1")
	for _, pair := range []struct{ src, dst string }{
		{srcResolve, filepath.Join(codeDir, "_resolve_tool.ps1")},
		{srcRecord, filepath.Join(agentDir, "record.ps1")},
	} {
		b, err := os.ReadFile(pair.src)
		if err != nil {
			t.Fatalf("read %s: %v", pair.src, err)
		}
		if err := os.WriteFile(pair.dst, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	env := filterEnv(os.Environ(), "TT_TOOL", "PATH")
	env = append(env, "PATH=/usr/bin:/bin")
	stdout, stderr, code := runPwshInDir(t, tmp, filepath.Join(agentDir, "record.ps1"), env)
	if code != 0 {
		t.Fatalf("expected exit 0 on missing tt, got %d\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "[SKIP]") {
		t.Fatalf("expected [SKIP] on stderr, got: %s", stderr)
	}
}

func TestPwshShowCurrentStatusJSON(t *testing.T) {
	script := filepath.Join(projectRoot(), "scripts", "utils", "show_current_status.ps1")
	stdout, stderr, code := runPwsh(t, script, nil)
	if code != 0 {
		t.Fatalf("show_current_status.ps1 failed: code=%d stderr=%s", code, stderr)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(stdout), &payload); err != nil {
		t.Fatalf("invalid JSON stdout: %v\nstdout=%s", err, stdout)
	}
	for _, key := range []string{"phase", "branch", "next_idea_id", "next_plan_id"} {
		if _, ok := payload[key]; !ok {
			t.Errorf("missing JSON key %q in %v", key, payload)
		}
	}
}

func TestPwshAgentRecordUnknownArg(t *testing.T) {
	script := filepath.Join(catalogScriptsRoot(), "code", "agent", "record.ps1")
	stub := writeArgEchoStub(t)
	env := append(filterEnv(os.Environ(), "TT_TOOL"), "TT_TOOL="+stub)
	_, stderr, code := runPwsh(t, script, env, "--not-a-real-flag")
	if code == 0 {
		t.Fatalf("expected non-zero exit for unknown arg, stderr=%s", stderr)
	}
	if !strings.Contains(stderr, "Unknown argument") {
		t.Fatalf("stderr should mention Unknown argument, got: %s", stderr)
	}
}

func TestPwshAgentRecordDryRunHelpPath(t *testing.T) {
	script := filepath.Join(catalogScriptsRoot(), "code", "agent", "record.ps1")
	stub := writeArgEchoStub(t)
	env := append(filterEnv(os.Environ(), "TT_TOOL"), "TT_TOOL="+stub)
	stdout, stderr, code := runPwsh(t, script, env, "--dry-run", "--print-payload", "--summary", "x", "--note", "y")
	if code != 0 {
		t.Fatalf("record.ps1 failed: code=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	joined := stdout + "\n" + stderr
	for _, want := range []string{"agent", "record", "--dry-run", "--print-payload", "--summary", "x", "--note", "y"} {
		if !strings.Contains(joined, want) {
			t.Errorf("stub output missing %q; out=%q err=%q", want, stdout, stderr)
		}
	}
}

func TestPwshIntakeRequiresSubcommand(t *testing.T) {
	script := filepath.Join(catalogScriptsRoot(), "code", "agent", "intake.ps1")
	stub := writeArgEchoStub(t)
	env := append(filterEnv(os.Environ(), "TT_TOOL"), "TT_TOOL="+stub)
	_, stderr, code := runPwsh(t, script, env)
	if code == 0 {
		t.Fatalf("expected non-zero without subcommand, stderr=%s", stderr)
	}
	if !strings.Contains(stderr, "Usage") {
		t.Fatalf("expected Usage in stderr, got: %s", stderr)
	}
}

func TestPwshPromptCompileUnknownArg(t *testing.T) {
	script := filepath.Join(catalogScriptsRoot(), "code", "prompt", "compile.ps1")
	stub := writeArgEchoStub(t)
	env := append(filterEnv(os.Environ(), "TT_TOOL"), "TT_TOOL="+stub)
	_, stderr, code := runPwsh(t, script, env, "--nope")
	if code == 0 {
		t.Fatalf("expected non-zero for unknown arg, stderr=%s", stderr)
	}
	if !strings.Contains(stderr, "Unknown argument") {
		t.Fatalf("stderr should mention Unknown argument, got: %s", stderr)
	}
}

func TestPwshCatalogBuildHelp(t *testing.T) {
	script := filepath.Join(catalogScriptsRoot(), "process", "build.ps1")
	stdout, stderr, code := runPwsh(t, script, nil, "--help")
	if code != 0 {
		t.Fatalf("build.ps1 --help failed: code=%d stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout+stderr, "Usage") {
		t.Fatalf("expected Usage, got stdout=%s stderr=%s", stdout, stderr)
	}
}

func TestPwshCatalogIntegrationHelp(t *testing.T) {
	script := filepath.Join(catalogScriptsRoot(), "process", "integration_test.ps1")
	stdout, stderr, code := runPwsh(t, script, nil, "--help")
	if code != 0 {
		t.Fatalf("integration_test.ps1 --help failed: code=%d stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout+stderr, "Usage") {
		t.Fatalf("expected Usage, got stdout=%s stderr=%s", stdout, stderr)
	}
}

func TestPwshWorkspaceBuildHelp(t *testing.T) {
	script := filepath.Join(projectRoot(), "scripts", "process", "build.ps1")
	stdout, stderr, code := runPwsh(t, script, nil, "--help")
	out := stdout + stderr
	if code != 0 {
		t.Fatalf("workspace build.ps1 --help failed: code=%d stderr=%s", code, stderr)
	}
	if !strings.Contains(out, "Usage") {
		t.Fatalf("expected Usage, got %s", out)
	}
	if !strings.Contains(out, "--backend-only") {
		t.Fatalf("expected --backend-only in Usage, got %s", out)
	}
}

func TestPwshWorkspaceIntegrationHelp(t *testing.T) {
	script := filepath.Join(projectRoot(), "scripts", "process", "integration_test.ps1")
	stdout, stderr, code := runPwsh(t, script, nil, "--help")
	out := stdout + stderr
	if code != 0 {
		t.Fatalf("workspace integration_test.ps1 --help failed: code=%d stderr=%s", code, stderr)
	}
	if !strings.Contains(out, "Usage") {
		t.Fatalf("expected Usage, got %s", out)
	}
	if !strings.Contains(out, "--categories") {
		t.Fatalf("expected --categories in Usage, got %s", out)
	}
}

func filterEnv(env []string, dropKeys ...string) []string {
	drop := map[string]struct{}{}
	for _, k := range dropKeys {
		drop[k] = struct{}{}
	}
	out := make([]string, 0, len(env))
	for _, e := range env {
		key := e
		if i := strings.IndexByte(e, '='); i >= 0 {
			key = e[:i]
		}
		if _, ok := drop[key]; ok {
			continue
		}
		out = append(out, e)
	}
	return out
}

// writeArgEchoStub creates a TT_TOOL stand-in that prints its argv (space-joined).
// Windows cannot execute a shebang-only file, so use .cmd there; elsewhere keep #!/bin/sh.
func writeArgEchoStub(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if runtime.GOOS == "windows" {
		path := filepath.Join(dir, "tt-stub.cmd")
		// %* mirrors sh "$*" (space-joined args) for substring assertions in tests.
		content := "@echo off\r\necho %*\r\n"
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	path := filepath.Join(dir, "tt-stub")
	content := "#!/bin/sh\nprintf '%s\\n' \"$*\"\n"
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}
