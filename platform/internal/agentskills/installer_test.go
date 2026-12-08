package agentskills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCanonicalCloudInstaller(t *testing.T) {
	directory := filepath.Join(filepath.Dir(canonicalSkill(t)), CloudInstallerSkillName)
	if err := ValidateCloudInstaller(directory, canonicalCloudVersion(t)); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(directory, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, mutation := range []string{"name", "component", "version", "extra file"} {
		t.Run(mutation, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), CloudInstallerSkillName)
			if err := os.Mkdir(root, 0755); err != nil {
				t.Fatal(err)
			}
			text := string(raw)
			switch mutation {
			case "name":
				text = strings.Replace(text, "name: loomspan-cloud-install", "name: other", 1)
			case "component":
				text = strings.Replace(text, "loomspan-component: cloud", "loomspan-component: framework", 1)
			case "version":
				text = strings.Replace(text, canonicalCloudVersion(t), "0.0.0", 1)
			case "extra file":
				if err := os.WriteFile(filepath.Join(root, "unexpected"), []byte("extra"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(root, "SKILL.md"), []byte(text), 0644); err != nil {
				t.Fatal(err)
			}
			if err := ValidateCloudInstaller(root, canonicalCloudVersion(t)); err == nil {
				t.Fatal("accepted invalid installer")
			}
		})
	}
}
