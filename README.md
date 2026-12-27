# Tokotachi - 常立

"The Immutable Foundation for AI Orchestration."

A monorepo for **AI-assisted development workflow automation**, built around a modular feature architecture with template-based scaffolding, Git worktrees, containerized development environments, and agent-driven workflows.

## Origin

Named after Kuni-no-Tokotachi-no-Kami, the first deity in Japanese mythology to appear and solidify the chaotic, drifting earth into a firm "foundation."

Just as the deity established the ground for all existence, Tokotachi eliminates the chaos of modern AI development environments. It provides a rock-solid, parallel execution platform where multiple AI agents and processes can thrive with absolute stability.

## Overview

**Tokotachi** provides a structured foundation for managing multiple development features in a single repository. Each feature is a component with its own source code, tests, dependencies, and, where needed, a containerized development environment. Git worktrees allow multiple branches to be developed in parallel.

The project is designed to work seamlessly with AI coding agents, enabling a specification → implementation plan → execution pipeline where both humans and AI collaborate through well-defined workflows.

### Key Highlights

- **Feature-based monorepo** — modules under `features/`, each with its own source code and dependencies
- **`tt` CLI** — a Go tool for managing worktrees, development containers, editors, agent prompts, and knowledge databases
- **Template catalog** — templates for scaffolding projects and features, and for importing upstream prompt updates
- **Agent workflows** — structured AI-assisted specification, planning, and implementation processes, distributed to Cursor, Antigravity, Codex, and Claude Code
- **Knowledge management** — a built-in backlog, additional knowledge databases, and long-term agent memory
- **Multi-platform support** — Linux, macOS, and Windows with multiple editor/container combinations

## Repository Structure

`tt` is built with `tt` itself.

```
tokotachi/
├── features/              # Feature implementations
│   ├── tt/                # tt CLI (Go)
│   ├── templatizer/       # Builds the distributable template catalog
│   ├── release-note/      # Release note generator
│   └── integration-test/  # Environment for Python integration tests
├── pkg/                   # Shared Go packages (worktrees, state, scaffold, editor, ...)
├── internal/              # Internal Go packages (command execution, forges, logging, ...)
├── catalog/               # Template catalog
│   ├── originals/         # Source of each template
│   └── scaffolds/         # Generated template packages and metadata
├── shared/                # Shared resources
│   ├── kdb/               # Shared knowledge database corpus
│   └── libs/              # Shared libraries
├── tests/                 # Project-level integration tests
│   ├── tt/                # tt integration tests (Go)
│   ├── release-note/      # Release note generator tests
│   └── live-gitlab/       # Tests against a GitLab instance
├── scripts/               # Build, test, and automation scripts
│   ├── code/              # Wrappers for agent memory and prompt commands
│   ├── dist/              # Distribution pipeline (tool/content release)
│   ├── dev/               # Developer environment setup utilities
│   ├── process/           # build.sh, integration_test.sh
│   └── utils/             # Utility and migration scripts
├── prompts/               # AI workflow specifications and rules
│   ├── phases/            # Specifications, plans, and investigations per phase and branch
│   ├── manifest/          # Canonical agent rules, skills, and workflows
│   └── memory/            # Long-term agent knowledge
├── .cursor/ .agent/ .codex/ .claude/   # Generated agent configuration
├── tools/                 # Tool manifests and Homebrew/Scoop definitions
├── releases/notes/        # Release notes
├── bin/                   # Build output (gitignored)
├── dist/                  # Distribution archives (gitignored)
└── work/                  # Git worktrees (mostly gitignored)
```

## Features

### tt — Development Environment Orchestrator

The core feature of this repository. `tt` manages Git worktrees and feature-level development environments across different **OS × Editor × Container** combinations, and distributes configuration and knowledge to AI coding agents.

#### Quick Start

Run these commands in a Git repository that uses Tokotachi:

```bash
# 1. Generate a new feature from a template
tt scaffold feature axsh-go-standard
# ... (answer prompts) ...

# 2. Start working — creates worktree, starts container, opens editor
tt open feature/bug-fix tt

# 3. Done — stops containers and deletes the worktree and branch
tt close feature/bug-fix
```

Replace `tt` in the second command with the name of the feature under `features/`. Omitting the feature creates the worktree and opens the editor without starting a container.

**`tt open`** runs `create → up → editor` in sequence. If the container is already running, the `up` step is automatically skipped.

**`tt close`** runs `down → delete` in sequence, with a confirmation prompt for uncommitted changes. Specifying a feature stops that feature's container; the worktree is deleted when no other features remain.

#### Hierarchical Branch Names

Branch names containing slashes are used as directory hierarchies. For example, `feature/team/foo` uses:

| Data | Location |
|---|---|
| Worktree | `work/feature/team/foo/` |
| Worktree state | `work/feature/team/foo.state.yaml` |
| Specifications and plans | `prompts/phases/<phase>/branches/feature/team/foo/` |
| Backlog work store | `shared/kdb/backlog/data/feature/team/foo/backlog.sqlite` |
| Memory skills | `prompts/memory/branches/feature/team/foo/BR-<merge-base>/skills/` |

The previous flat backlog work store is migrated automatically when the branch's backlog is next opened. To migrate existing memory packages, run `./scripts/utils/migration/migrate_memory_branch_packages.sh` to preview the changes, then run it with `--apply`.

#### Editor Selection

The editor is resolved in the following priority order:

1. `--editor` flag (e.g. `tt open mybranch tt --editor code`)
2. `TT_EDITOR` environment variable
3. Feature-level or global configuration
4. Default value: **cursor**

You can customize editor commands and arguments in `~/.kotoshiro/tokotachi/editor.yaml`, under the `user.editors` section. Built-in editors are `code` (VSCode), `cursor`, `ag` (Antigravity IDE), and `claude` (Claude Code). See [pkg/editor/config.go](pkg/editor/config.go) for the configuration format.

#### Primitive Commands

These are the building-block commands that perform a single operation each:

```bash
# Worktree management
tt create <branch>                           # Create a branch and worktree
tt delete <branch>                           # Delete worktree and branch
tt delete <branch> --force                   # Force delete even if branch not merged
tt delete <branch> --depth 5 --yes           # Recursive nested worktree deletion

# Container management
tt up <branch> <feature>                     # Start the development container
tt up <branch> <feature> --ssh               # Start with SSH mode
tt up <branch> <feature> --rebuild           # Rebuild the container image
tt up <branch> <feature> --no-build          # Skip building the container image
tt down <branch> <feature>                   # Stop and remove the container

# Editor management
tt editor <branch> [feature]                 # Open the editor for a branch
tt editor <branch> [feature] --editor cursor # Specify editor (code|cursor|ag|claude)
tt editor <branch> [feature] --attach        # DevContainer attach to running container
```

#### Syntax Sugar Commands

These combine multiple primitive commands into a single operation:

```bash
# open = create → up → editor (all-in-one start)
tt open <branch> [feature]                   # Create worktree, start container, and open editor
tt open <branch> [feature] --editor code     # Specify editor to use

# close = down → delete (all-in-one teardown)
tt close <branch> [feature]                  # Stop containers and delete worktree
tt close <branch> [feature] --force          # Force close even if branch not merged
tt close <branch> [feature] --depth 5 --yes  # Recursive close with auto-confirm
```

#### Utility Commands

```bash
# Container interaction
tt status <branch> [feature]                 # Show worktree and container status
tt shell <branch> <feature>                  # Open a shell in the container
tt exec <branch> <feature> -- go test ./...  # Execute a command in the container

# Project management
tt list                                      # List all worktree branches
tt list [branch]                             # List features for a specific branch
tt list --json --path --update --full        # Output options
tt list --forge gitlab --update              # Force GitLab host for code-status update
tt merge <branch>                            # Merge a branch into its base branch locally
tt pr <branch> [feature]                     # Create a Pull/Merge Request (gh or glab)
tt pr --forge gitlab <branch> [feature]      # Force GitLab MR path (--forge > TT_FORGE > origin URL)
tt doctor                                    # Check repository health and config
tt doctor --forge gitlab                     # Force GitLab tool checks (glab)
tt doctor --fix --json                       # Auto-fix with JSON output
tt version                                   # Print the tt version
tt help <command>                            # Show help for a command

# Scaffolding
tt scaffold [category] [name]                # Generate project structure from templates
tt scaffold --list                           # List available templates
tt scaffold --rollback                       # Rollback last scaffold operation
tt scaffold project axsh-go-standard --update # Prepare an update of prompts/manifest for merging
```

#### Agent Prompts and Knowledge

```bash
# Preview and deploy prompt manifests to all supported coding agents
tt prompt update --target all --dry-run
tt prompt update --target all
tt prompt tags                               # List available selection tags

# Built-in backlog
tt kdb backlog add --phase 000-foundation --branch main --title 'Check deployment' --kind '確認事項' --file-name check-deployment
tt kdb backlog list
tt kdb backlog status                        # Import the shared corpus if needed and show differences
tt kdb backlog pack                          # Write changed items to the shared corpus

# All knowledge databases
tt kdb-track list
tt kdb-track status-all

# Agent memory
tt agent status
tt agent intake list --status pending
```

Edit agent rules, skills, and workflows in `prompts/manifest/code_content/`, then deploy them with `tt prompt update`. See [Prompt Manifest Update](prompts/manifest/code_content/capabilities/prompt-manifest-update.md) and [Knowledge Database](prompts/manifest/code_content/capabilities/knowledge-database.md).

#### Global Flags

```bash
--verbose      # Show debug logs
--dry-run      # Show planned actions without executing
--report FILE  # Write execution report to Markdown file
--env          # Show environment variables in report
```

## Installation

### Pre-built Binaries (Recommended)

Download the latest release from [GitHub Releases](https://github.com/axsh/tokotachi/releases). Each archive contains a directory named after the release version, such as `tt-v0.11.0/`.

#### Linux / macOS

```bash
# Download (replace OS and ARCH as needed: linux/darwin, amd64/arm64)
curl -LO https://github.com/axsh/tokotachi/releases/latest/download/tt_linux_amd64.tar.gz

# Extract
mkdir -p tt-install
tar xzf tt_linux_amd64.tar.gz -C tt-install

# Move to PATH (use the directory name extracted from the archive)
sudo mv tt-install/tt-*/tt /usr/local/bin/
```

#### macOS (Apple Silicon)

```bash
curl -LO https://github.com/axsh/tokotachi/releases/latest/download/tt_darwin_arm64.tar.gz
mkdir -p tt-install
tar xzf tt_darwin_arm64.tar.gz -C tt-install
sudo mv tt-install/tt-*/tt /usr/local/bin/
```

#### Windows

**Option A: Installer Script (Recommended)**

Installs to `%LOCALAPPDATA%\Axsh\Tokotachi\bin` and configures user PATH. No admin privileges required.

1. Download `tt_windows_amd64.zip` from [Releases](https://github.com/axsh/tokotachi/releases).
2. Extract the zip file and open PowerShell in the extracted `tt-v<version>` directory.
3. Run:

```powershell
powershell -ExecutionPolicy Bypass -File .\install.ps1
```

Open a new terminal and verify with `tt --version`.

To uninstall, run the following command from the same extracted directory:

```powershell
powershell -ExecutionPolicy Bypass -File .\uninstall.ps1
```

**Option B: Manual Install**

1. Download `tt_windows_amd64.zip` from [Releases](https://github.com/axsh/tokotachi/releases)
2. Extract the zip file
3. Move `tt-v<version>\tt.exe` to a directory in your `PATH`

---

## Build and Developer Tools

To build from source, you need **Go 1.25+**, **Python 3** with PyYAML, **Git**, and **Bash** (Git Bash on Windows). **Docker** is required for container-based development environments.

### Bootstrapping Development Environment

To build and install all CLI developer tools defined in `tools/manifests/`:

```bash
./scripts/dev/bootstrap.sh
```

### Building and Installing Tools Individually

You can build and install a specific tool (such as `tt`) using individual pipeline scripts:

```bash
# Build the binaries for all supported platforms (outputs to dist/tt/)
./scripts/dist/tool/internal/build.sh tt

# Copy the binary for the current platform to bin/tt (bin/tt.exe on Windows)
./scripts/dev/install-tools.sh tt

# Verify
./bin/tt version        # Windows: ./bin/tt.exe version
```

---

## Running Tests

Test automation scripts are located in the [scripts/process/](scripts/process) directory.

### 1. Build & Unit Tests

To compile all modules and run Go package unit tests (excluding the `tests/` directory):

```bash
./scripts/process/build.sh

# Go backend only
./scripts/process/build.sh --backend-only
```

- If this script fails (Exit Code != 0), do not proceed to integration tests. Fix all compilation and unit test errors first.

### 2. Integration & E2E Tests

To run integration tests in the `tests/` directory (supporting Go test suites and Python test setups):

```bash
# Run all integration tests
./scripts/process/integration_test.sh

# Run tests under a specific category (e.g., tests/tt/)
./scripts/process/integration_test.sh --categories "tt"

# Run a specific test case name (passed to Go's -run filter)
./scripts/process/integration_test.sh --categories "tt" --specify "TestEditor_CustomEditorDynamicLaunch"

# Resume from the last failed test
./scripts/process/integration_test.sh --resume
```

---

## Release and GitHub Distribution

Release and publishing pipelines are automated via scripts located in the [scripts/dist/](scripts/dist) directory. See also [scripts/dist/README.md](scripts/dist/README.md).

### 1. Tool Release (tt)

The following sequence publishes the version commit before creating the GitHub Release, so that the release tag points to the source containing the same version. Publishing requires GitHub CLI (`gh`) credentials.

```bash
VERSION=v0.12.0

# 1. Embed the version and build cross-platform binaries
./scripts/dist/tool/internal/set_embedded_version.sh features/tt/internal/version/version.go "$VERSION"
./scripts/dist/tool/internal/build.sh tt

# 2. Write release notes to releases/notes/$VERSION.md and copy them to releases/notes/latest.md
cp "releases/notes/$VERSION.md" releases/notes/latest.md

# 3. Package
./scripts/dist/tool/internal/package.sh tt "$VERSION"
```

> [!TIP]
> **Verify before publishing**:
> You can manually verify the packaged artifacts (e.g., check that the correct binaries and Windows installer scripts/README are included inside the zip/tar.gz files) under `dist/tt/<version>/` before proceeding to the publish step.

```bash
# 4. Commit and push the version and release notes
git add -- features/tt/internal/version/version.go "releases/notes/$VERSION.md" releases/notes/latest.md
git commit -m "chore(tt): bump embedded version to $VERSION"
git push origin HEAD

# 5. Tag the release commit and publish to GitHub Releases
git tag "$VERSION"
git push origin "$VERSION"
./scripts/dist/tool/internal/publish.sh tt "$VERSION"
```

After publishing, update the download URLs and checksums in [Homebrew](tools/installers/homebrew/Formula/tt.rb) and [Scoop](tools/installers/scoop/tt.json) using `dist/tt/<version>/checksums.txt`.

#### All-in-One Release Script

The all-in-one script embeds the version, builds, generates release notes, packages, commits the version, and publishes:

```bash
# A. Release by incrementing patch version (e.g., v2.0.0 -> v2.0.1)
./scripts/dist/tool/release.sh tt

# B. Release with a specific version name
./scripts/dist/tool/release.sh tt v2.1.0

# C. Release by incrementing minor version (e.g., v2.0.1 -> v2.1.0)
./scripts/dist/tool/release.sh tt +v0.1
```

> [!WARNING]
> The all-in-one script does not push the version commit before publishing. `gh release create` creates a new tag on the remote default branch, which may not contain that commit. The release note generator also reads merge commits only, so changes pushed directly to `main` need hand-written release notes. Use the step-by-step flow above to control both.

### 2. Content Release (Catalog Templates)

Runs the build and unit tests, regenerates `catalog/scaffolds/`, `catalog.yaml`, and `meta.yaml` from `catalog/originals/`, then commits and pushes the generated catalog to the current branch:

```bash
./scripts/dist/content/release.sh
```

---

## Development Workflow

### Development Loop (AI-Assisted)

The standard development phases are:

```
  Investigation (optional) ──> Specification ──> Implementation Plan ──> Execution ──> Verification
```

#### Workflow Phases

1. **Investigation** — Investigate the codebase and save the report in `prompts/phases/<phase>/branches/<branch>/investigations/` using the [investigate](prompts/manifest/code_content/procedures/investigate.md) workflow.
2. **Specification** — Capture requirements in `prompts/phases/<phase>/branches/<branch>/ideas/` using the [create-specification](prompts/manifest/code_content/procedures/create-specification.md) workflow.
3. **Implementation Plan** — Generate a detailed technical plan in `prompts/phases/<phase>/branches/<branch>/plans/` using the [create-implementation-plan](prompts/manifest/code_content/procedures/create-implementation-plan.md) workflow.
4. **Execution** — Implement code, tests, and catalog modifications using the [execute-implementation-plan](prompts/manifest/code_content/procedures/execute-implementation-plan.md) workflow.
5. **Verification** — Verify changes by running the [build-pipeline](prompts/manifest/code_content/procedures/build-pipeline.md) workflow, and record manual verification steps with [create-reproducible-report](prompts/manifest/code_content/procedures/create-reproducible-report.md).

In the standard flow, a human reviews the specification and the implementation plan before execution. After reviewing a specification, the [execute-all-after-spec](prompts/manifest/code_content/procedures/execute-all-after-spec.md) workflow can run planning, implementation, and verification without stopping between these steps.

## Contributing

### Creating a New Feature

New features are generated from templates using the `scaffold` command and placed under `features/`:

```bash
tt scaffold --list
tt scaffold feature axsh-go-standard
```

### Updating Agent Configuration

Edit the canonical templates in `prompts/manifest/code_content/`, mirror shared changes to `catalog/originals/axsh/go-standard-project/base/`, and deploy with `tt prompt update --target all`.

### Rules and Standards

- [Project Instructions](prompts/manifest/code_content/policies/project-instructions.md)
- [Coding Rules](prompts/manifest/code_content/policies/coding-rules.md)
- [Testing Rules](prompts/manifest/code_content/policies/testing-rules.md)
- [Planning Rules](prompts/manifest/code_content/policies/planning-rules.md)
- [Logging Rules](prompts/manifest/code_content/policies/logging-rules.md)
- [Web Security Rules](prompts/manifest/code_content/policies/web-security-rules.md)
- [Vibe Coding Standard](prompts/manifest/code_content/refs/vibe-coding-standard.md)

## Tech Stack

| Component | Technology |
|---|---|
| Core CLI | Go 1.25, Cobra |
| Backlog storage | Embedded SQLite, JSON corpus |
| Testing | Go `testing`, `testify`; Python (integration) |
| Configuration | YAML (`gopkg.in/yaml.v3`) |
| Containers | Docker, Dev Containers |
| Automation Scripts | Bash, PowerShell |

## License

This project is licensed under the [GNU General Public License v3.0](LICENSE).
