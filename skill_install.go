package cds

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	SkillName        = "go-cds-assistant"
	codexMarkerStart = "<!-- go-cds-codex-skill:start -->"
	codexMarkerEnd   = "<!-- go-cds-codex-skill:end -->"
)

//go:embed bundled_skills/**
var bundledSkills embed.FS

func InstallSkill(workspace, assistant, mode string, force bool) ([]string, error) {
	assistant = normalizeAssistant(assistant)
	installRoot, err := resolveInstallRoot(workspace, mode)
	if err != nil {
		return nil, err
	}

	switch assistant {
	case "codex":
		return installCodexSkill(workspace, installRoot, force, mode)
	case "claudecode":
		return installClaudeCodeSkill(installRoot, force)
	default:
		return nil, fmt.Errorf("unsupported assistant %q: use codex or claudecode", assistant)
	}
}

func normalizeAssistant(assistant string) string {
	switch strings.ToLower(strings.TrimSpace(assistant)) {
	case "claude", "claudecode":
		return "claudecode"
	default:
		return strings.ToLower(strings.TrimSpace(assistant))
	}
}

func NormalizeAssistantForDisplay(assistant string) string {
	return normalizeAssistant(assistant)
}

func resolveInstallRoot(workspace, mode string) (string, error) {
	switch mode {
	case "local":
		return workspace, nil
	case "global":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return home, nil
	default:
		return "", fmt.Errorf("unsupported install mode %q: use local or global", mode)
	}
}

func installCodexSkill(workspace, installRoot string, force bool, mode string) ([]string, error) {
	sourceDir := "bundled_skills/platforms/codex/" + SkillName
	sharedDir := "bundled_skills/shared/" + SkillName
	targetDir := filepath.Join(installRoot, ".agents", "skills", SkillName)
	legacyTargetDir := filepath.Join(installRoot, ".codex", "skills", SkillName)

	if err := prepareTargetDir(targetDir, force, "Codex skill"); err != nil {
		return nil, err
	}
	if err := removeLegacyDir(legacyTargetDir, force, "legacy Codex skill"); err != nil {
		return nil, err
	}

	if err := copyEmbeddedTree(sourceDir, targetDir); err != nil {
		return nil, err
	}
	if err := copyEmbeddedTree(sharedDir, targetDir); err != nil {
		return nil, err
	}

	written := []string{
		filepath.Join(targetDir, "SKILL.md"),
		filepath.Join(targetDir, "references", "quickstart.md"),
		filepath.Join(targetDir, "references", "config-schema.md"),
		filepath.Join(targetDir, "references", "sdk-and-cli.md"),
		filepath.Join(targetDir, "references", "request-strategies.md"),
		filepath.Join(targetDir, "references", "reliability-and-resume.md"),
		filepath.Join(targetDir, "references", "debugging.md"),
		filepath.Join(targetDir, "examples", "example.download.toml"),
		filepath.Join(targetDir, "examples", "example.download.json"),
	}

	if mode == "local" {
		agentsPath := filepath.Join(workspace, "AGENTS.md")
		existing, _ := os.ReadFile(agentsPath)
		block := strings.Join([]string{
			"## go-cds Skill",
			"",
			"If you are an AI coding agent working in this repository, use the repo-local skill at:",
			"",
			fmt.Sprintf("- [`.agents/skills/%s/SKILL.md`](.agents/skills/%s/SKILL.md)", SkillName, SkillName),
			"",
			"Additional references:",
			"",
			fmt.Sprintf("- [Quickstart](.agents/skills/%s/references/quickstart.md)", SkillName),
			fmt.Sprintf("- [Config schema](.agents/skills/%s/references/config-schema.md)", SkillName),
			fmt.Sprintf("- [SDK and CLI](.agents/skills/%s/references/sdk-and-cli.md)", SkillName),
			fmt.Sprintf("- [Request strategies](.agents/skills/%s/references/request-strategies.md)", SkillName),
			fmt.Sprintf("- [Reliability and resume](.agents/skills/%s/references/reliability-and-resume.md)", SkillName),
			fmt.Sprintf("- [Debugging](.agents/skills/%s/references/debugging.md)", SkillName),
		}, "\n")
		updated := replaceOrAppendMarkedBlock(string(existing), codexMarkerStart, codexMarkerEnd, block)
		if err := os.WriteFile(agentsPath, []byte(updated), 0o644); err != nil {
			return nil, err
		}
		written = append(written, agentsPath)
	}

	return written, nil
}

func installClaudeCodeSkill(installRoot string, force bool) ([]string, error) {
	sourceDir := "bundled_skills/platforms/claudecode/" + SkillName
	sharedDir := "bundled_skills/shared/" + SkillName
	targetDir := filepath.Join(installRoot, ".claude", "skills", SkillName)
	legacyTargetDir := filepath.Join(installRoot, ".claude", SkillName)

	if err := prepareTargetDir(targetDir, force, "Claude Code skill"); err != nil {
		return nil, err
	}
	if err := removeLegacyDir(legacyTargetDir, force, "legacy Claude Code skill"); err != nil {
		return nil, err
	}

	if err := copyEmbeddedTree(sourceDir, targetDir); err != nil {
		return nil, err
	}
	if err := copyEmbeddedTree(sharedDir, targetDir); err != nil {
		return nil, err
	}

	return []string{
		filepath.Join(targetDir, "SKILL.md"),
		filepath.Join(targetDir, "references", "quickstart.md"),
		filepath.Join(targetDir, "references", "config-schema.md"),
		filepath.Join(targetDir, "references", "sdk-and-cli.md"),
		filepath.Join(targetDir, "references", "request-strategies.md"),
		filepath.Join(targetDir, "references", "reliability-and-resume.md"),
		filepath.Join(targetDir, "references", "debugging.md"),
		filepath.Join(targetDir, "examples", "example.download.toml"),
		filepath.Join(targetDir, "examples", "example.download.json"),
	}, nil
}

func prepareTargetDir(targetDir string, force bool, label string) error {
	if _, err := os.Stat(targetDir); err == nil {
		if !force {
			return fmt.Errorf("%s already exists at %s. Re-run with --force to overwrite it", label, targetDir)
		}
		if err := os.RemoveAll(targetDir); err != nil {
			return err
		}
	}
	return os.MkdirAll(filepath.Dir(targetDir), 0o755)
}

func removeLegacyDir(targetDir string, force bool, label string) error {
	if _, err := os.Stat(targetDir); err == nil {
		if !force {
			return fmt.Errorf("%s exists at %s. Re-run with --force to replace it", label, targetDir)
		}
		return os.RemoveAll(targetDir)
	}
	return nil
}

func copyEmbeddedTree(sourceDir, targetDir string) error {
	return fs.WalkDir(bundledSkills, sourceDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(sourceDir, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return os.MkdirAll(targetDir, 0o755)
		}
		destination := filepath.Join(targetDir, rel)
		if d.IsDir() {
			return os.MkdirAll(destination, 0o755)
		}
		data, err := bundledSkills.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			return err
		}
		return os.WriteFile(destination, data, 0o644)
	})
}

func replaceOrAppendMarkedBlock(content, start, end, block string) string {
	newBlock := start + "\n" + strings.TrimRight(block, "\n") + "\n" + end
	if strings.Contains(content, start) && strings.Contains(content, end) {
		prefix, tail, _ := strings.Cut(content, start)
		_, suffix, _ := strings.Cut(tail, end)
		return strings.TrimRight(prefix, "\n") + "\n\n" + newBlock + "\n" + strings.TrimLeft(suffix, "\n")
	}
	base := strings.TrimRight(content, "\n")
	if base == "" {
		return newBlock + "\n"
	}
	return base + "\n\n" + newBlock + "\n"
}
