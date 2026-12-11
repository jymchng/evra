package runtime_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jymchng/onlybash/internal/runtime"
)

func TestWorkspaceArtifactChecksum(t *testing.T) {
	t.Parallel()
	ws, err := runtime.NewWorkspace(t.TempDir(), "ses_art")
	if err != nil {
		t.Fatalf("NewWorkspace: %v", err)
	}
	data := []byte("artifact payload")
	ref, checksum, err := ws.WriteArtifact("summary.md", data)
	if err != nil {
		t.Fatalf("WriteArtifact: %v", err)
	}
	if ref != "artifact://ses_art/summary.md" {
		t.Fatalf("ref = %q", ref)
	}
	sum := sha256.Sum256(data)
	if checksum != "sha256:"+hex.EncodeToString(sum[:]) {
		t.Fatalf("checksum = %q", checksum)
	}
	// The bytes landed in artifact/, not workspace/.
	if _, err := os.Stat(filepath.Join(ws.Workspace, "summary.md")); !os.IsNotExist(err) {
		t.Fatalf("artifact written into the scratch workspace: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(ws.Artifact, "summary.md"))
	if err != nil {
		t.Fatalf("read artifact: %v", err)
	}
	if string(got) != string(data) {
		t.Fatalf("artifact content = %q", got)
	}
	// A second write overwrites atomically.
	if _, _, err := ws.WriteArtifact("summary.md", []byte("v2")); err != nil {
		t.Fatalf("rewrite: %v", err)
	}
	got, _ = os.ReadFile(filepath.Join(ws.Artifact, "summary.md"))
	if string(got) != "v2" {
		t.Fatalf("artifact after rewrite = %q", got)
	}
}

func TestWorkspaceRejectsUnsafeArtifactNames(t *testing.T) {
	t.Parallel()
	ws, err := runtime.NewWorkspace(t.TempDir(), "ses_art")
	if err != nil {
		t.Fatalf("NewWorkspace: %v", err)
	}
	for _, name := range []string{"../escape", "a/b", "..", string([]byte{0})} {
		if _, _, err := ws.WriteArtifact(name, []byte("x")); err == nil {
			t.Errorf("WriteArtifact(%q) accepted an unsafe name", name)
		}
	}
}

func TestWorkspaceSymlinkEscape(t *testing.T) {
	t.Parallel()
	outside := t.TempDir()
	root := t.TempDir()
	ws, err := runtime.NewWorkspace(root, "ses_link")
	if err != nil {
		t.Fatalf("NewWorkspace: %v", err)
	}
	// A symlink inside the workspace pointing at an outside directory must not
	// let a resolved path escape.
	if err := os.Symlink(outside, filepath.Join(ws.Workspace, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := ws.Resolve("link/file.txt"); err == nil {
		t.Fatal("resolved a path through a symlink that leaves the workspace")
	}
}

func TestWorkspaceTranscriptPath(t *testing.T) {
	t.Parallel()
	ws, err := runtime.NewWorkspace(t.TempDir(), "ses_t")
	if err != nil {
		t.Fatalf("NewWorkspace: %v", err)
	}
	if want := filepath.Join(ws.Memory, "transcript.json"); ws.TranscriptPath() != want {
		t.Fatalf("TranscriptPath = %q, want %q", ws.TranscriptPath(), want)
	}
	if !strings.HasSuffix(ws.Base(), "ses_t") {
		t.Fatalf("Base = %q", ws.Base())
	}
}
