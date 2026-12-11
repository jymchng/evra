package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSkill(t *testing.T, root, dir, content string) string {
	t.Helper()
	p := filepath.Join(root, dir)
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p, FileName), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDiscoverPrecedenceAndParsing(t *testing.T) {
	t.Parallel()
	home, user, proj := t.TempDir(), t.TempDir(), t.TempDir()
	writeSkill(t, filepath.Join(home, "skills"), "pdf", "---\nname: pdf\ndescription: \"Fill PDF forms: use for any .pdf\"\nallowed-tools: Bash, Read\n---\n# PDF\nRun scripts/fill.py\n")
	writeSkill(t, filepath.Join(proj, ".claude", "skills"), "pdf", "---\nname: pdf\ndescription: project copy\n---\nbody\n")
	writeSkill(t, filepath.Join(proj, ".claude", "skills"), "deploy", "---\nname: deploy\ndescription: >\n  Deploy the app\n  to staging.\ndisable-model-invocation: true\nargument-hint: \"[env]\"\n---\nDeploy to $ARGUMENTS now.\n")
	writeSkill(t, filepath.Join(user, ".claude", "skills"), "bad", "no frontmatter")
	writeSkill(t, filepath.Join(user, ".claude", "skills"), "Bad_Name", "---\nname: Bad_Name\ndescription: x\n---\n")

	got, problems := Discover(Roots(home, user, proj))
	if len(got) != 2 || got[0].Name != "deploy" || got[1].Name != "pdf" {
		t.Fatalf("skills %+v", got)
	}
	if len(problems) != 2 {
		t.Fatalf("problems %v", problems)
	}
	pdf := got[1]
	if pdf.Scope != ScopeUser || pdf.Description != "Fill PDF forms: use for any .pdf" || strings.Join(pdf.AllowedTools, ",") != "Bash,Read" {
		t.Fatalf("pdf %+v", pdf)
	}
	dep := got[0]
	if dep.Description != "Deploy the app to staging." || dep.ModelInvocable || !dep.UserInvocable || dep.ArgumentHint != "[env]" || dep.Scope != ScopeProject {
		t.Fatalf("deploy %+v", dep)
	}
	body, err := dep.Body()
	if err != nil || body != "Deploy to $ARGUMENTS now." {
		t.Fatalf("body %q %v", body, err)
	}
	if e := Expand(body, "prod"); e != "Deploy to prod now." {
		t.Fatalf("expand %q", e)
	}
}

func TestExpand(t *testing.T) {
	t.Parallel()
	cases := []struct{ body, args, want string }{
		{"Do it.", "", "Do it."},
		{"Do it.", "fast", "Do it.\n\nARGUMENTS: fast"},
		{"Fix issue $0 in $1 ($ARGUMENTS)", "42 api", "Fix issue 42 in api (42 api)"},
		{"Use $2", "a", "Use "},
	}
	for _, c := range cases {
		if got := Expand(c.body, c.args); got != c.want {
			t.Errorf("Expand(%q,%q)=%q want %q", c.body, c.args, got, c.want)
		}
	}
}

func TestFilesAndReadFileConfined(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := writeSkill(t, root, "kit", "---\ndescription: kit\n---\nSee reference.md\n")
	_ = os.MkdirAll(filepath.Join(dir, "scripts"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "reference.md"), []byte("ref"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "scripts", "run.sh"), []byte("echo"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "secret"), []byte("no"), 0o644)
	_ = os.Symlink(filepath.Join(root, "secret"), filepath.Join(dir, "link"))
	sk, err := Load(dir)
	if err != nil || sk.Name != "kit" {
		t.Fatalf("load %+v %v", sk, err)
	}
	files := strings.Join(sk.Files(), ",")
	if !strings.Contains(files, "reference.md") || !strings.Contains(files, "scripts/run.sh") || strings.Contains(files, FileName) {
		t.Fatalf("files %s", files)
	}
	if s, err := sk.ReadFile("reference.md"); err != nil || s != "ref" {
		t.Fatalf("read %q %v", s, err)
	}
	for _, bad := range []string{"../secret", "/etc/passwd", "link"} {
		if _, err := sk.ReadFile(bad); err == nil {
			t.Fatalf("%s escaped the skill directory", bad)
		}
	}
}
