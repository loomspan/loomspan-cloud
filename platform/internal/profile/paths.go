package profile

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type PathEnvironment struct {
	Home          string
	AppData       string
	LocalAppData  string
	XDGConfigHome string
	XDGStateHome  string
}

func CurrentPathEnvironment() PathEnvironment {
	home, _ := os.UserHomeDir()
	return PathEnvironment{
		Home:          home,
		AppData:       os.Getenv("APPDATA"),
		LocalAppData:  os.Getenv("LOCALAPPDATA"),
		XDGConfigHome: os.Getenv("XDG_CONFIG_HOME"),
		XDGStateHome:  os.Getenv("XDG_STATE_HOME"),
	}
}

func ResolveConfigPath(selected string) (string, error) {
	if selected == "" {
		var err error
		selected, err = defaultConfigPath(CurrentPathEnvironment())
		if err != nil {
			return "", err
		}
	}
	absolute, err := filepath.Abs(selected)
	if err != nil {
		return "", fmt.Errorf("resolve config path: %w", err)
	}
	return filepath.Clean(absolute), nil
}

func ResolveProfileDirectory(configPath string) (string, error) {
	parent := filepath.Dir(configPath)
	_, statErr := os.Lstat(parent)
	created := os.IsNotExist(statErr)
	if statErr != nil && !created {
		return "", fmt.Errorf("inspect profile directory: %w", statErr)
	}
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return "", fmt.Errorf("create profile directory: %w", err)
	}
	if created {
		if err := protectNewDirectory(parent); err != nil {
			return "", fmt.Errorf("protect profile directory: %w", err)
		}
	}
	resolved, err := resolveSafeDirectory(parent)
	if err != nil {
		return "", fmt.Errorf("profile directory is unsafe: %w", err)
	}
	return resolved, nil
}

func DefaultWorkspacePath(profileDirectory string) (string, error) {
	parent, err := defaultWorkspaceParent(CurrentPathEnvironment())
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, WorkspaceLeaf(profileDirectory)), nil
}

// PrepareManualUploadsRoot keeps persistent uploads out of the disposable
// workspace. Call before opening the workspace, which can clean its contents.
func (profile *Profile) PrepareManualUploadsRoot(workspacePath string) (string, error) {
	root := filepath.Join(profile.Directory, "manual-uploads")
	work, err := filepath.Abs(workspacePath)
	if err != nil {
		return "", fmt.Errorf("resolve work directory: %w", err)
	}
	resolvedWork, err := resolveExistingAncestors(work)
	if err != nil {
		return "", fmt.Errorf("resolve work directory: %w", err)
	}
	if containsPath(root, resolvedWork) || containsPath(resolvedWork, root) {
		return "", fmt.Errorf("work directory overlaps the persistent manual uploads directory")
	}
	if err := os.Mkdir(root, 0o700); err == nil {
		if err := protectNewDirectory(root); err != nil {
			return "", fmt.Errorf("protect manual uploads directory: %w", err)
		}
	} else if !os.IsExist(err) {
		return "", fmt.Errorf("create manual uploads directory: %w", err)
	}
	resolved, err := resolveSafeDirectory(root)
	if err != nil {
		return "", fmt.Errorf("manual uploads directory is unsafe: %w", err)
	}
	if err := verifyProtectedDirectory(resolved); err != nil {
		return "", fmt.Errorf("manual uploads directory protection: %w", err)
	}
	for _, pair := range [][2]string{{resolved, resolvedWork}, {resolvedWork, resolved}} {
		overlap, err := containsDirectory(pair[0], pair[1])
		if err != nil {
			return "", fmt.Errorf("check work and manual uploads directory overlap: %w", err)
		}
		if overlap {
			return "", fmt.Errorf("work directory overlaps the persistent manual uploads directory")
		}
	}
	return resolved, nil
}

// Workspace selections may include new subdirectories below an existing alias.
func resolveExistingAncestors(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if !os.IsNotExist(err) {
		return resolved, err
	}
	parent := filepath.Dir(path)
	if parent == path {
		return "", err
	}
	resolved, err = resolveExistingAncestors(parent)
	if err != nil {
		return "", err
	}
	return filepath.Join(resolved, filepath.Base(path)), nil
}

func containsPath(parent, child string) bool {
	relative, err := filepath.Rel(parent, child)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

// Comparing directory identities also covers case-insensitive filesystems on
// hosts where filepath.Rel compares paths case-sensitively.
func containsDirectory(parent, child string) (bool, error) {
	parentInfo, err := os.Stat(parent)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for {
		childInfo, err := os.Stat(child)
		if err == nil && os.SameFile(parentInfo, childInfo) {
			return true, nil
		}
		if err != nil && !os.IsNotExist(err) {
			return false, err
		}
		next := filepath.Dir(child)
		if next == child {
			return false, nil
		}
		child = next
	}
}

func WorkspaceLeaf(profileDirectory string) string {
	normalized := filepath.Clean(profileDirectory)
	if pathCaseInsensitive {
		normalized = strings.ToLower(normalized)
	}
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}
