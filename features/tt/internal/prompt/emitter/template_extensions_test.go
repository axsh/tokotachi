package emitter

import "testing"

func TestResolveTemplateVars_ExtensionCapability(t *testing.T) {
	ctx := BuildTemplateContext("cursor", TargetPaths{
		Rules:  ".cursor/rules/",
		Skills: ".cursor/skills/",
	})
	got := ResolveTemplateVars("Use {{capability:example.billing}}.", ctx)
	want := "Use .cursor/skills/example.billing/SKILL.md."
	if got != want {
		t.Fatalf("ResolveTemplateVars() = %q, want %q", got, want)
	}
}
