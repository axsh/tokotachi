package compiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCompile_ReadmeOnlySucceeds(t *testing.T) {
	tmpDir := t.TempDir()
	copyTestdata(t, filepath.Join("testdata", "valid"), tmpDir)
	readme := filepath.Join(tmpDir, "prompts", "manifest", "extensions", "README.md")
	if err := os.MkdirAll(filepath.Dir(readme), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(readme, []byte("# extensions\n"), 0644); err != nil {
		t.Fatal(err)
	}

	result, err := Compile(CompileOptions{
		ProjectPath: filepath.Join(tmpDir, "prompts", "manifest", "project.yaml"),
		DryRun:      true,
	})
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	if len(result.Errors) > 0 {
		t.Fatalf("Compile() errors: %v", result.Errors)
	}
}

func TestComputeSourceDigest_ReadmeDoesNotChangeDigest(t *testing.T) {
	tmpDir := t.TempDir()
	copyTestdata(t, filepath.Join("testdata", "valid"), tmpDir)
	projectPath := filepath.Join(tmpDir, "prompts", "manifest", "project.yaml")
	cfg, err := LoadConfig(projectPath)
	if err != nil {
		t.Fatal(err)
	}
	d1, err := ComputeSourceDigest(cfg, tmpDir, nil, "")
	if err != nil {
		t.Fatal(err)
	}

	readme := filepath.Join(tmpDir, "prompts", "manifest", "extensions", "README.md")
	if err := os.MkdirAll(filepath.Dir(readme), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(readme, []byte("# extensions\n"), 0644); err != nil {
		t.Fatal(err)
	}

	d2, err := ComputeSourceDigest(cfg, tmpDir, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if d1 != d2 {
		t.Fatal("digest changed after adding a skipped extensions README")
	}
}

func TestCompile_NoExtensionsSucceeds(t *testing.T) {
	projectPath := filepath.Join("testdata", "valid", "prompts", "manifest", "project.yaml")
	result, err := Compile(CompileOptions{
		ProjectPath: projectPath,
		DryRun:      true,
	})
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	if len(result.Errors) > 0 {
		t.Fatalf("Compile() errors: %v", result.Errors)
	}
}

func TestComputeSourceDigest_ExtensionChangesDigest(t *testing.T) {
	tmpDir := t.TempDir()
	copyTestdata(t, filepath.Join("testdata", "valid"), tmpDir)
	projectPath := filepath.Join(tmpDir, "prompts", "manifest", "project.yaml")
	cfg, err := LoadConfig(projectPath)
	if err != nil {
		t.Fatal(err)
	}
	d1, err := ComputeSourceDigest(cfg, tmpDir, nil, "")
	if err != nil {
		t.Fatal(err)
	}

	capDir := filepath.Join(tmpDir, "prompts", "manifest", "extensions", "billing", "capabilities")
	if err := os.MkdirAll(capDir, 0755); err != nil {
		t.Fatal(err)
	}
	content := "---\napiVersion: agent.meta/v1\nkind: capability\nid: example\ntitle: Example\ndescription: demo\nbody: inline\n---\n\n# Example\n"
	if err := os.WriteFile(filepath.Join(capDir, "example.md"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	d2, err := ComputeSourceDigest(cfg, tmpDir, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if d1 == d2 {
		t.Fatal("digest did not change after adding an extension manifest")
	}
}

func TestCompile_ExtensionCapabilityNamespaced(t *testing.T) {
	tmpDir := t.TempDir()
	copyTestdata(t, filepath.Join("testdata", "valid"), tmpDir)
	capDir := filepath.Join(tmpDir, "prompts", "manifest", "extensions", "billing", "capabilities")
	if err := os.MkdirAll(capDir, 0755); err != nil {
		t.Fatal(err)
	}
	content := "---\napiVersion: agent.meta/v1\nkind: capability\nid: example\ntitle: Example\ndescription: demo\nbody: inline\n---\n\n# Example\n"
	if err := os.WriteFile(filepath.Join(capDir, "example.md"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	result, err := Compile(CompileOptions{
		ProjectPath: filepath.Join(tmpDir, "prompts", "manifest", "project.yaml"),
		DryRun:      true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Errors) > 0 {
		t.Fatalf("Compile() errors: %v", result.Errors)
	}
	found := false
	for _, e := range result.Resolved.Entities["capability"] {
		if e.ID == "example.billing" {
			found = true
		}
		if e.ID == "example" {
			t.Fatal("extension capability kept local id example")
		}
	}
	if !found {
		t.Fatal("compiled capability example.billing not found")
	}
}
