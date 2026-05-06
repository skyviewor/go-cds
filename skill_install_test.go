package cds

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallCodexSkillLocal(t *testing.T) {
	workspace := t.TempDir()

	written, err := InstallSkill(workspace, "codex", "local", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(written) == 0 {
		t.Fatal("expected written paths")
	}

	skillPath := filepath.Join(workspace, ".agents", "skills", SkillName, "SKILL.md")
	if _, err := os.Stat(skillPath); err != nil {
		t.Fatalf("expected skill file: %v", err)
	}

	agentsPath := filepath.Join(workspace, "AGENTS.md")
	data, err := os.ReadFile(agentsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), ".agents/skills/"+SkillName+"/SKILL.md") {
		t.Fatal("expected AGENTS.md to reference installed skill")
	}
}

func TestInstallClaudeSkillGlobal(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	written, err := InstallSkill(t.TempDir(), "claude", "global", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(written) == 0 {
		t.Fatal("expected written paths")
	}

	skillPath := filepath.Join(home, ".claude", "skills", SkillName, "SKILL.md")
	if _, err := os.Stat(skillPath); err != nil {
		t.Fatalf("expected skill file: %v", err)
	}
}
