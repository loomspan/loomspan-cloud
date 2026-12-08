package agentskills

import (
	"fmt"
	"os"
	"path/filepath"
	"unicode/utf8"
)

const CloudInstallerSkillName = "loomspan-cloud-install"

// ValidateCloudInstaller checks the Cloud-owned instruction-only installer.
func ValidateCloudInstaller(directory, expectedVersion string) error {
	if filepath.Base(directory) != CloudInstallerSkillName {
		return fmt.Errorf("installer directory must be %q", CloudInstallerSkillName)
	}
	if err := rejectLinkedRoot(directory); err != nil {
		return err
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return err
	}
	if len(entries) != 1 || entries[0].Name() != "SKILL.md" {
		return fmt.Errorf("installer must contain exactly SKILL.md")
	}
	info, err := entries[0].Info()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || isReparsePoint(info) {
		return fmt.Errorf("installer manifest must be a regular file")
	}
	raw, err := os.ReadFile(filepath.Join(directory, "SKILL.md"))
	if err != nil {
		return err
	}
	if !utf8.Valid(raw) || len(raw) > maxInstructionBytes {
		return fmt.Errorf("installer manifest is oversized or invalid UTF-8")
	}
	frontmatter, body, err := splitFrontmatter(raw)
	if err != nil {
		return err
	}
	if len(body) == 0 || estimatedTokens(body) > maxRecommendedTokens {
		return fmt.Errorf("installer instructions are empty or exceed token budget")
	}
	return validateManifest(frontmatter, expectedVersion, CloudInstallerSkillName, "cloud")
}
