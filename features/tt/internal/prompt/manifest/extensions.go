package manifest

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/axsh/tokotachi/pkg/branchpath"
)

var appNamePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

var windowsReservedApp = regexp.MustCompile(`^(CON|PRN|AUX|NUL|COM[1-9]|LPT[1-9])$`)

func validExtensionAppName(name string) bool {
	return appNamePattern.MatchString(name) && !windowsReservedApp.MatchString(strings.ToUpper(name))
}

var extensionKinds = map[string]string{
	"policies":     "policy",
	"procedures":   "procedure",
	"capabilities": "capability",
	"refs":         "skip",
}

// LoadExtensions reads prompts/manifest/extensions under manifestDir.
// A missing directory returns no entities and no errors.
func LoadExtensions(manifestDir string) ([]*Entity, []ValidationError) {
	extRoot := filepath.Join(manifestDir, "extensions")
	info, err := os.Lstat(extRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, []ValidationError{{File: extRoot, Message: err.Error()}}
	}
	if branchpath.IsLink(info) {
		return nil, []ValidationError{{File: extRoot, Message: "extensions directory must not be a symbolic link or junction"}}
	}
	if !info.IsDir() {
		return nil, []ValidationError{{File: extRoot, Message: "extensions must be a directory"}}
	}

	entries, err := os.ReadDir(extRoot)
	if err != nil {
		return nil, []ValidationError{{File: extRoot, Message: err.Error()}}
	}

	var entities []*Entity
	var errors []ValidationError
	for _, entry := range entries {
		appPath := filepath.Join(extRoot, entry.Name())
		appInfo, statErr := os.Lstat(appPath)
		if statErr != nil {
			errors = append(errors, ValidationError{File: appPath, Message: statErr.Error()})
			continue
		}
		if branchpath.IsLink(appInfo) {
			errors = append(errors, ValidationError{File: appPath, Message: "extension app entry must be a real directory"})
			continue
		}
		if !appInfo.IsDir() {
			// Files directly under extensions/ are documentation, not app directories.
			continue
		}
		app := entry.Name()
		if !validExtensionAppName(app) {
			errors = append(errors, ValidationError{File: appPath, Message: fmt.Sprintf("invalid extension app name %q", app)})
			continue
		}
		appEntities, appErrors := loadExtensionApp(appPath, app)
		entities = append(entities, appEntities...)
		errors = append(errors, appErrors...)
	}
	return entities, errors
}

func loadExtensionApp(appPath, app string) ([]*Entity, []ValidationError) {
	entries, err := os.ReadDir(appPath)
	if err != nil {
		return nil, []ValidationError{{File: appPath, Message: err.Error()}}
	}
	var entities []*Entity
	var errors []ValidationError
	for _, entry := range entries {
		kind, ok := extensionKinds[entry.Name()]
		path := filepath.Join(appPath, entry.Name())
		info, statErr := os.Lstat(path)
		if statErr != nil {
			errors = append(errors, ValidationError{File: path, Message: statErr.Error()})
			continue
		}
		if !ok || !info.IsDir() || branchpath.IsLink(info) {
			errors = append(errors, ValidationError{File: path, Message: "extension app may contain only policies, procedures, capabilities, and refs directories"})
			continue
		}
		kindEntities, kindErrors := loadExtensionKind(path, app, kind)
		entities = append(entities, kindEntities...)
		errors = append(errors, kindErrors...)
	}
	return entities, errors
}

func loadExtensionKind(dir, app, wantKind string) ([]*Entity, []ValidationError) {
	var entities []*Entity
	var errors []ValidationError
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			errors = append(errors, ValidationError{File: path, Message: walkErr.Error()})
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, statErr := os.Lstat(path)
		if statErr != nil {
			errors = append(errors, ValidationError{File: path, Message: statErr.Error()})
			return nil
		}
		if branchpath.IsLink(info) {
			errors = append(errors, ValidationError{File: path, Message: "extension file must not be a symbolic link"})
			return nil
		}
		if filepath.Ext(path) != ".md" {
			errors = append(errors, ValidationError{File: path, Message: "extension manifests must be .md files"})
			return nil
		}
		entity, parseErr := ParseEntity(path)
		if parseErr != nil {
			errors = append(errors, ValidationError{File: path, Message: parseErr.Error()})
			return nil
		}
		stem := strings.TrimSuffix(filepath.Base(path), ".md")
		if entity.ID != stem {
			errors = append(errors, ValidationError{File: path, Message: fmt.Sprintf("id %q must match file name %q", entity.ID, stem)})
			return nil
		}
		if entity.Kind != wantKind {
			errors = append(errors, ValidationError{File: path, Message: fmt.Sprintf("kind %q does not match directory kind %q", entity.Kind, wantKind)})
			return nil
		}
		entity.ExtensionApp = app
		entity.LocalID = entity.ID
		entities = append(entities, entity)
		return nil
	})
	if err != nil {
		errors = append(errors, ValidationError{File: dir, Message: err.Error()})
	}
	return entities, errors
}

// NamespaceExtensions rewrites extension IDs to {id}.{app-name} after schema validation.
func NamespaceExtensions(entities []*Entity) {
	localCaps := map[string]map[string]bool{}
	localAny := map[string]map[string]string{}
	for _, e := range entities {
		if e.ExtensionApp == "" {
			continue
		}
		if localAny[e.ExtensionApp] == nil {
			localAny[e.ExtensionApp] = map[string]string{}
		}
		localAny[e.ExtensionApp][e.LocalID] = e.Kind
		if e.Kind == "capability" {
			if localCaps[e.ExtensionApp] == nil {
				localCaps[e.ExtensionApp] = map[string]bool{}
			}
			localCaps[e.ExtensionApp][e.LocalID] = true
		}
	}

	for _, e := range entities {
		if e.ExtensionApp == "" || e.LocalID == "" {
			continue
		}
		namespaced := e.LocalID + "." + e.ExtensionApp
		e.ID = namespaced
		if e.Raw == nil {
			e.Raw = map[string]any{}
		}
		e.Raw["id"] = namespaced
		rewriteUses(e, localCaps[e.ExtensionApp], e.ExtensionApp)
		rewriteBodyRefs(e, localAny[e.ExtensionApp], e.ExtensionApp)
	}
}

func rewriteUses(e *Entity, caps map[string]bool, app string) {
	raw, ok := e.Raw["uses_capabilities"]
	if !ok {
		return
	}
	list, ok := raw.([]any)
	if !ok {
		return
	}
	for i, item := range list {
		id := fmt.Sprintf("%v", item)
		if caps[id] {
			list[i] = id + "." + app
		}
	}
	e.Raw["uses_capabilities"] = list
}

func rewriteBodyRefs(e *Entity, locals map[string]string, app string) {
	body, ok := e.Raw["body"].(string)
	if !ok || body == "" {
		return
	}
	ids := make([]string, 0, len(locals))
	for id := range locals {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return len(ids[i]) > len(ids[j]) })
	for _, id := range ids {
		kind := locals[id]
		refKind := kind
		if kind == "skip" {
			continue
		}
		from := "{{" + refKind + ":" + id + "}}"
		to := "{{" + refKind + ":" + id + "." + app + "}}"
		body = strings.ReplaceAll(body, from, to)
	}
	e.Raw["body"] = body
}
