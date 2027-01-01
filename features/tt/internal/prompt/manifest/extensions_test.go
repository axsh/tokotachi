package manifest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeExtFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func capMD(id, extra string) string {
	return "---\napiVersion: agent.meta/v1\nkind: capability\nid: " + id + "\ntitle: " + id + "\ndescription: demo\nbody: inline\n" + extra + "---\n\n# " + id + "\n"
}

func TestLoadExtensions_MissingDir(t *testing.T) {
	dir := t.TempDir()
	entities, errs := LoadExtensions(dir)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(entities) != 0 {
		t.Fatalf("expected no entities, got %d", len(entities))
	}
}

func TestLoadExtensions_NamespaceIDs(t *testing.T) {
	dir := t.TempDir()
	writeExtFile(t, filepath.Join(dir, "extensions", "billing", "capabilities", "example.md"), capMD("example", ""))
	writeExtFile(t, filepath.Join(dir, "extensions", "search", "capabilities", "example.md"), capMD("example", ""))

	entities, errs := LoadExtensions(dir)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(entities) != 2 {
		t.Fatalf("got %d entities, want 2", len(entities))
	}
	NamespaceExtensions(entities)

	got := map[string]bool{}
	for _, e := range entities {
		got[e.ID] = true
		if e.Raw["id"] != e.ID {
			t.Errorf("Raw id %v != ID %s", e.Raw["id"], e.ID)
		}
	}
	if !got["example.billing"] || !got["example.search"] {
		t.Fatalf("namespaced ids = %v", got)
	}
}

func TestLoadExtensions_RejectsInvalidAppNames(t *testing.T) {
	for _, name := range []string{"Billing", "billing.app"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeExtFile(t, filepath.Join(dir, "extensions", name, "capabilities", "example.md"), capMD("example", ""))
			_, errs := LoadExtensions(dir)
			if len(errs) == 0 {
				t.Fatalf("expected error for app name %q", name)
			}
		})
	}
}

func TestValidExtensionAppName_Reserved(t *testing.T) {
	if validExtensionAppName("con") || validExtensionAppName("COM1") || validExtensionAppName("lpt9") {
		t.Fatal("reserved Windows names must be rejected")
	}
	if !validExtensionAppName("billing") {
		t.Fatal("billing should be accepted")
	}
}

func TestLoadExtensions_IgnoresRootFiles(t *testing.T) {
	dir := t.TempDir()
	writeExtFile(t, filepath.Join(dir, "extensions", "README.md"), "# extensions\n")
	writeExtFile(t, filepath.Join(dir, "extensions", "notes.txt"), "ignored\n")
	writeExtFile(t, filepath.Join(dir, "extensions", ".gitkeep"), "")

	entities, errs := LoadExtensions(dir)
	if len(errs) != 0 {
		t.Fatalf("root files must be ignored, got errors: %v", errs)
	}
	if len(entities) != 0 {
		t.Fatalf("expected no entities, got %d", len(entities))
	}
}

func TestLoadExtensions_RootFilesDoNotHideApps(t *testing.T) {
	dir := t.TempDir()
	writeExtFile(t, filepath.Join(dir, "extensions", "README.md"), "# extensions\n")
	writeExtFile(t, filepath.Join(dir, "extensions", "billing", "capabilities", "example.md"), capMD("example", ""))

	entities, errs := LoadExtensions(dir)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(entities) != 1 {
		t.Fatalf("got %d entities, want 1", len(entities))
	}
	NamespaceExtensions(entities)
	if entities[0].ID != "example.billing" {
		t.Fatalf("namespaced id = %s, want example.billing", entities[0].ID)
	}
}

func TestLoadExtensions_RejectsUnknownLayout(t *testing.T) {
	dir := t.TempDir()
	writeExtFile(t, filepath.Join(dir, "extensions", "README.md"), "# extensions\n")
	writeExtFile(t, filepath.Join(dir, "extensions", "billing", "notes.md"), capMD("notes", ""))
	_, errs := LoadExtensions(dir)
	if len(errs) == 0 {
		t.Fatal("expected error for app-level notes.md")
	}

	dir2 := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir2, "extensions", "billing", "safety"), 0755); err != nil {
		t.Fatal(err)
	}
	_, errs = LoadExtensions(dir2)
	if len(errs) == 0 {
		t.Fatal("expected error for unknown subdirectory safety")
	}
}

func TestLoadExtensions_RejectsIDFilenameMismatch(t *testing.T) {
	dir := t.TempDir()
	writeExtFile(t, filepath.Join(dir, "extensions", "billing", "capabilities", "example.md"), capMD("other", ""))
	_, errs := LoadExtensions(dir)
	if len(errs) == 0 {
		t.Fatal("expected id/filename mismatch error")
	}
}

func TestNamespaceExtensions_RewritesSameAppUses(t *testing.T) {
	dir := t.TempDir()
	writeExtFile(t, filepath.Join(dir, "extensions", "billing", "capabilities", "example.md"), capMD("example", ""))
	writeExtFile(t, filepath.Join(dir, "extensions", "billing", "capabilities", "helper.md"),
		capMD("helper", "uses_capabilities:\n  - example\n  - portable-file-references\n"))

	entities, errs := LoadExtensions(dir)
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	NamespaceExtensions(entities)

	var helper *Entity
	for _, e := range entities {
		if e.LocalID == "helper" {
			helper = e
		}
	}
	if helper == nil {
		t.Fatal("helper not loaded")
	}
	uses, _ := helper.Raw["uses_capabilities"].([]any)
	if len(uses) != 2 {
		t.Fatalf("uses_capabilities = %v", helper.Raw["uses_capabilities"])
	}
	if uses[0] != "example.billing" {
		t.Errorf("same-app ref = %v, want example.billing", uses[0])
	}
	if uses[1] != "portable-file-references" {
		t.Errorf("code_content ref = %v, want portable-file-references", uses[1])
	}

	code := &Entity{ID: "portable-file-references", Kind: "capability", FilePath: "code.md", Raw: map[string]any{}}
	all := append(entities, code)
	if errs := ValidateReferences(all, nil, dir); len(errs) != 0 {
		t.Fatalf("expected rewritten refs to resolve, got %v", errs)
	}

	helper.Raw["uses_capabilities"] = []any{"missing.billing"}
	if errs := ValidateReferences(all, nil, dir); len(errs) == 0 {
		t.Fatal("expected missing reference to fail")
	}
}

func TestNamespaceExtensions_RewritesLocalBodyRefs(t *testing.T) {
	dir := t.TempDir()
	writeExtFile(t, filepath.Join(dir, "extensions", "billing", "capabilities", "example.md"), capMD("example", ""))
	body := capMD("helper", "")
	body = strings.Replace(body, "# helper", "See {{capability:example}} and {{capability:portable-file-references}}.", 1)
	writeExtFile(t, filepath.Join(dir, "extensions", "billing", "capabilities", "helper.md"), body)

	entities, errs := LoadExtensions(dir)
	if len(errs) != 0 {
		t.Fatalf("load errors: %v", errs)
	}
	NamespaceExtensions(entities)
	for _, e := range entities {
		if e.LocalID != "helper" {
			continue
		}
		got, _ := e.Raw["body"].(string)
		if !strings.Contains(got, "{{capability:example.billing}}") {
			t.Errorf("local body ref not rewritten: %s", got)
		}
		if !strings.Contains(got, "{{capability:portable-file-references}}") {
			t.Errorf("code_content body ref changed: %s", got)
		}
	}
}
