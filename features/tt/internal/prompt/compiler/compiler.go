package compiler

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/axsh/tokotachi/features/tt/internal/prompt/emitter"
	"github.com/axsh/tokotachi/features/tt/internal/prompt/manifest"
	"github.com/axsh/tokotachi/features/tt/internal/prompt/memory"
)

// CompileOptions holds options for the compile pipeline
type CompileOptions struct {
	ProjectPath string
	Paths       *PathConfig
	DryRun      bool
	Target      string
	Apply       bool
	EmitMode    emitter.EmitMode
	EmitDryRun  bool
	Tags        []string // normalized selection tags; empty defaults to baseline
	TagRefs     string   // include|strict; empty defaults to include
}

// CompileResult holds the output of the compile pipeline
type CompileResult struct {
	ResolvedYAML string // generated resolved manifest content
	Resolved     *manifest.ResolvedManifest
	Errors       []manifest.ValidationError
	EmitResult   *emitter.EmitResult // emitted files info for coordinated cleanup
}

func newEmitterForTarget(target string, paths *PathConfig) (emitter.Emitter, error) {
	switch target {
	case "antigravity":
		return emitter.NewAntigravityEmitter(paths.Workspace, paths.DeployRoot, paths.PromptsDir), nil
	case "cursor":
		return emitter.NewCursorEmitter(paths.Workspace, paths.DeployRoot, paths.PromptsDir), nil
	case "claude-code":
		return emitter.NewClaudeCodeEmitter(paths.Workspace, paths.DeployRoot, paths.PromptsDir), nil
	case "codex":
		return emitter.NewCodexEmitter(paths.Workspace, paths.DeployRoot, paths.PromptsDir), nil
	default:
		return nil, fmt.Errorf("unknown emitter target: %s", target)
	}
}

// Compile executes the full parse -> validate -> resolve -> generate pipeline
func Compile(opts CompileOptions) (*CompileResult, error) {
	result := &CompileResult{}

	paths, err := resolvePathsFromOptions(opts)
	if err != nil {
		return nil, err
	}

	rootDir := paths.Workspace

	// 1. Load config
	cfg, err := LoadConfig(paths.ProjectYAML)
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}

	// 3. Parse all entities
	entities, parseErrors := manifest.ParseAllEntities(cfg, rootDir)
	result.Errors = append(result.Errors, parseErrors...)

	extEntities, extErrors := manifest.LoadExtensions(filepath.Dir(paths.ProjectYAML))
	result.Errors = append(result.Errors, extErrors...)
	entities = append(entities, extEntities...)

	// 4. Parse all arch docs
	archPattern := cfg.Sources["memory_docs"]
	var memDocs []*manifest.MemoryDoc
	if archPattern != "" {
		var fmErrors []manifest.ValidationError
		memDocs, fmErrors = memory.ParseAllMemoryDocs(rootDir, archPattern)
		result.Errors = append(result.Errors, fmErrors...)
	}

	// 5. Schema validation
	validator, err := manifest.NewValidator(paths.SchemasDir)
	if err != nil {
		return nil, fmt.Errorf("failed to create validator: %w", err)
	}
	for _, e := range entities {
		schemaErrors := validator.ValidateSchema(e)
		result.Errors = append(result.Errors, schemaErrors...)
	}

	manifest.NamespaceExtensions(entities)

	// 6. ID uniqueness
	idErrors := manifest.ValidateIDUniqueness(entities, memDocs)
	result.Errors = append(result.Errors, idErrors...)

	// 7. Reference integrity
	refErrors := manifest.ValidateReferences(entities, memDocs, rootDir)
	result.Errors = append(result.Errors, refErrors...)

	// 8. If validation errors exist, return without generating
	if len(result.Errors) > 0 {
		return result, nil
	}

	tags := opts.Tags
	if len(tags) == 0 {
		tags = []string{manifest.BaselineTag}
	}
	tagRefs := opts.TagRefs
	if tagRefs == "" {
		tagRefs = manifest.TagRefsInclude
	}
	if _, err := manifest.NormalizeTagRefsMode(tagRefs); err != nil {
		return nil, fmt.Errorf("invalid tag-refs: %w", err)
	}

	// 8b. Tag selection (sets Entity.Selected; include/strict reference modes)
	selErrors := manifest.ApplyTagSelection(entities, tags, tagRefs)
	result.Errors = append(result.Errors, selErrors...)
	if len(result.Errors) > 0 {
		return result, nil
	}

	// 9. Resolve
	resolved, err := manifest.Resolve(cfg, entities, memDocs)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve manifest: %w", err)
	}
	result.Resolved = resolved

	// 10. Marshal resolved manifest
	resolvedYAML, err := manifest.MarshalResolvedManifest(resolved)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal resolved manifest: %w", err)
	}
	result.ResolvedYAML = resolvedYAML

	// 11. Write files (unless DryRun)
	if !opts.DryRun {
		resolvedPath := paths.ResolvedManifestAbs()
		if err := writeFile(resolvedPath, resolvedYAML); err != nil {
			return nil, fmt.Errorf("failed to write resolved manifest: %w", err)
		}
	}

	// 13. Call emitter if Target is specified
	if opts.Target != "" {
		emitObj, err := newEmitterForTarget(opts.Target, paths)
		if err != nil {
			return nil, err
		}
		apply := opts.Apply && !opts.DryRun
		buildDir := paths.BuildDirAbs()
		emitOpts := emitter.EmitOptions{
			Mode:   opts.EmitMode,
			DryRun: opts.EmitDryRun,
		}
		if emitOpts.Mode == "" {
			emitOpts.Mode = emitter.EmitModeOverwrite
		}
		emitResult, err := emitObj.Emit(resolved, buildDir, apply, emitOpts)
		if err != nil {
			return nil, fmt.Errorf("failed to emit target %s: %w", opts.Target, err)
		}
		result.EmitResult = emitResult
	}

	return result, nil
}

// writeFile writes content to a file, creating parent directories if needed
func writeFile(path, content string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create directory %s: %w", dir, err)
	}
	return os.WriteFile(path, []byte(content), 0644)
}
