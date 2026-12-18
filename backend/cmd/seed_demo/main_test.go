package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizational_profile"
)

func TestDemoEvidenceFileIsPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX file modes are not enforced by Windows")
	}
	t.Chdir(t.TempDir())
	orgID := uuid.New()
	path, _, err := ensureDemoEvidenceFile(orgID)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{filepath.Dir(path), path} {
		info, err := os.Stat(target)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Fatalf("%s mode %o exposes demo evidence to group/other", target, info.Mode().Perm())
		}
	}
}

func TestDemoProfileUsesCompleteDefaultProfile(t *testing.T) {
	if len(organizational_profile.DefaultProfileItems) != 72 {
		t.Fatalf("DefaultProfileItems length = %d, want 72", len(organizational_profile.DefaultProfileItems))
	}

	codes := make(map[string]struct{}, len(organizational_profile.DefaultProfileItems))
	for _, item := range organizational_profile.DefaultProfileItems {
		codes[item.Code] = struct{}{}
	}

	for code := range demoProfilePatches {
		if _, ok := codes[code]; !ok {
			t.Fatalf("demoProfilePatches contains unknown profile code %q", code)
		}
	}
}

func TestDefaultProfileItemPatchSetsTargetForEveryFunction(t *testing.T) {
	for i, item := range organizational_profile.DefaultProfileItems {
		patch := defaultProfileItemPatch(item, i)
		if patch.Current != 0 {
			t.Fatalf("default patch current for %s = %d, want 0", item.Code, patch.Current)
		}
		if patch.Target <= 0 || patch.Target > 5 {
			t.Fatalf("default patch target for %s = %d, want 1..5", item.Code, patch.Target)
		}
		if patch.Status != "not_started" {
			t.Fatalf("default patch status for %s = %q, want not_started", item.Code, patch.Status)
		}
	}
}
