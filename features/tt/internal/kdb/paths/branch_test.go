package paths

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBranchID(t *testing.T) {
	long := strings.Repeat("a", 80)
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "main", "main-" + hash8("main")},
		{"slash", "feature/x", "feature-x-" + hash8("feature/x")},
		{"hyphen_name_differs_by_hash", "feature-x", "feature-x-" + hash8("feature-x")},
		{"leading_dot", ".hidden", "-hidden-" + hash8(".hidden")},
		{"windows_reserved_base", "CON", "CON-" + hash8("CON")},
		// Each of the 9 UTF-8 bytes of 日本語 becomes one hyphen.
		{"non_ascii_becomes_hyphens", "日本語", strings.Repeat("-", 9) + "-" + hash8("日本語")},
		{"colon_and_space", "a b:c", "a-b-c-" + hash8("a b:c")},
		{"cut_to_64_bytes", long, long[:64] + "-" + hash8(long)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := BranchID(tc.in)
			if got != tc.want {
				t.Fatalf("BranchID(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestBranchIDNeverContainsPathSeparators(t *testing.T) {
	for _, in := range []string{"a/b", `a\b`, "a:b", "a*b", "a?b", `a"b`, "a<b>c", "a|b", "a\tb"} {
		got := BranchID(in)
		if strings.ContainsAny(got, `/\:*?"<>|`+"\t") {
			t.Fatalf("BranchID(%q) = %q contains a forbidden character", in, got)
		}
	}
}

func TestBranchIDDistinguishesCollidingSlugs(t *testing.T) {
	if BranchID("feature/x") == BranchID("feature-x") {
		t.Fatal("feature/x and feature-x must map to different folders")
	}
}

func TestCurrentBranch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatalf("git is required: %v", err)
	}
	dir := t.TempDir()
	runGit(t, dir, "init", "-q", "-b", "feature/test")
	runGit(t, dir, "-c", "user.email=t@example.com", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "init")

	got, err := CurrentBranch(dir)
	if err != nil {
		t.Fatalf("CurrentBranch: %v", err)
	}
	if got != "feature/test" {
		t.Fatalf("CurrentBranch = %q, want feature/test", got)
	}

	runGit(t, dir, "checkout", "-q", "--detach")
	got, err = CurrentBranch(dir)
	if err != nil {
		t.Fatalf("CurrentBranch detached: %v", err)
	}
	if !strings.HasPrefix(got, "detached-") || len(got) <= len("detached-") {
		t.Fatalf("detached HEAD = %q, want detached-<short commit>", got)
	}
}

func TestCurrentBranchNotAWorkTree(t *testing.T) {
	dir := t.TempDir()
	if _, err := CurrentBranch(filepath.Clean(dir)); err == nil {
		t.Fatal("CurrentBranch must fail outside a git work tree")
	}
}

// hash8 is the expected hash suffix: the first 8 hex digits of SHA-256(name).
func hash8(name string) string {
	sum := sha256.Sum256([]byte(name))
	return hex.EncodeToString(sum[:])[:8]
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}
