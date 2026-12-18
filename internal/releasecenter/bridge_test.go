package releasecenter

import (
	"context"
	"crypto/sha512"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReleaseCenterBridge(t *testing.T) {
	cli := os.Getenv("MAYOI_TEST_CLI")
	if cli == "" {
		t.Skip("set MAYOI_TEST_CLI to a built candidate")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	tool := Tool{node, cli, "1.1.0"}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := Hello(ctx, tool); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"build", "publish"} {
		prompted := false
		_, err := tool.Run(ctx, map[string]any{"method": method, "env": "prod", "projects": []string{"microapp"}}, func(e Event) Answer {
			prompted = e.Event == "confirmationRequired" && strings.Contains(e.Text, "microapp")
			return Answer{}
		})
		if !prompted || err == nil || !strings.Contains(err.Error(), "未确认") {
			t.Fatalf("%s prompt=%t err=%v", method, prompted, err)
		}
	}
}
func TestReleaseCenterRuntime(t *testing.T) {
	t.Setenv("NPM_TOKEN", "test")
	t.Setenv("npm_config_registry", "https://example.invalid")
	t.Setenv("I18N_TEST_TOKEN", "test")
	dir := t.TempDir()
	env := strings.Join(toolEnv(filepath.Join(dir, "node"), dir, true), " ")
	if strings.Contains(env, "TOKEN") || strings.Contains(env, "example.invalid") {
		t.Fatal("credentials inherited")
	}
	if !Newer("1.10.0", "1.2.0") || Newer("1.0.1", "1.1.0") {
		t.Fatal("version comparison")
	}
	if err := os.WriteFile(filepath.Join(dir, "active"), []byte("../invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if Current(dir, "node").CLI != "" {
		t.Fatal("invalid pointer")
	}
}

func TestReleaseCenterInstall(t *testing.T) {
	candidate := os.Getenv("MAYOI_TEST_PACKAGE")
	if candidate == "" {
		t.Skip("set MAYOI_TEST_PACKAGE to test anonymous registry and local candidate")
	}
	root := t.TempDir()
	t.Setenv("HOME", root)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	p, err := Latest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	current, err := Install(ctx, root, p)
	if err != nil {
		t.Fatal(err)
	}
	if Current(root, current.Node) != current {
		t.Fatal("active pointer missing")
	}
	data, err := os.ReadFile(candidate)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(data) }))
	defer server.Close()
	p.Version = "1.1.0"
	p.Dist.Tarball = server.URL
	p.Dist.Integrity = "sha512-invalid"
	if _, err = Install(ctx, root, p); err == nil || Current(root, current.Node) != current {
		t.Fatal("bad package replaced working installation")
	}
	sum := sha512.Sum512(data)
	p.Dist.Integrity = "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
	if p.Version == current.Version {
		return
	}
	tool, err := Install(ctx, root, p)
	if err != nil {
		t.Fatal(err)
	}
	if Current(root, current.Node) != tool {
		t.Fatal("upgrade failed")
	}
	if _, err = os.Stat(current.CLI); err != nil {
		t.Fatal("previous version removed")
	}
}

func TestReleaseCenterManagedNode(t *testing.T) {
	if os.Getenv("MAYOI_TEST_MANAGED_NODE") != "1" {
		t.Skip("opt in to download the pinned macOS runtime")
	}
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("PATH", "/usr/bin:/bin")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	tmp, err := os.MkdirTemp(root, "runtime-test")
	if err != nil {
		t.Fatal(err)
	}
	node, err := installNode(ctx, root, tmp)
	if err != nil {
		t.Fatal(err)
	}
	if path, v := Runtime(ctx, root); path != node || v != "v"+nodeVersion {
		t.Fatal("managed runtime was not reused", path, v)
	}
}
