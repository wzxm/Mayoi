package releasecenter

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/mod/semver"
)

const registry = "https://npm.mogulinker.com/"
const nodeVersion = "22.22.0"

var installLock sync.Mutex
var versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
var httpClient = &http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func toolDir(cli string) string { return filepath.Dir(cli) }
func toolEnv(node, dir string, install bool) []string {
	env := []string{"PATH=" + filepath.Dir(node) + string(os.PathListSeparator) + os.Getenv("PATH")}
	for _, s := range os.Environ() {
		k, _, _ := strings.Cut(s, "=")
		if slices.Contains([]string{"LANG", "TMPDIR", "HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY", "NODE_EXTRA_CA_CERTS"}, strings.ToUpper(k)) || (!install && (k == "HOME" || k == "SSH_AUTH_SOCK" || strings.HasPrefix(k, "I18N_"))) {
			env = append(env, s)
		}
	}
	if install {
		env = append(env, "HOME="+dir, "NPM_CONFIG_USERCONFIG=/dev/null", "NPM_CONFIG_GLOBALCONFIG="+filepath.Join(dir, "empty.npmrc"))
	}
	return env
}
func download(ctx context.Context, url string, w io.Writer, limit int64) error {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("下载失败 HTTP %d", res.StatusCode)
	}
	n, err := io.Copy(w, io.LimitReader(res.Body, limit+1))
	if n > limit {
		return errors.New("下载文件过大")
	}
	return err
}

type Package struct {
	Version string
	Dist    struct{ Tarball, Integrity string }
}

func Latest(ctx context.Context) (Package, error) {
	var p Package
	var buf strings.Builder
	if err := download(ctx, registry+"mogu-build", &buf, 8<<20); err != nil {
		return p, err
	}
	var meta struct {
		Tags     map[string]string `json:"dist-tags"`
		Versions map[string]Package
	}
	if err := json.Unmarshal([]byte(buf.String()), &meta); err != nil {
		return p, err
	}
	v := meta.Tags["latest"]
	p = meta.Versions[v]
	if p.Version != v || !versionPattern.MatchString(v) || p.Dist.Tarball != registry+"mogu-build/-/mogu-build-"+v+".tgz" || !strings.HasPrefix(p.Dist.Integrity, "sha512-") {
		return Package{}, errors.New("私服版本或下载地址无效")
	}
	return p, nil
}
func Newer(v, old string) bool { return semver.Compare("v"+v, "v"+old) > 0 }
func probe(ctx context.Context, node, dir string) (string, bool) {
	if !filepath.IsAbs(node) {
		return "", false
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	check := func(path string) string {
		cmd := exec.CommandContext(ctx, path, "--version")
		cmd.Dir = dir
		cmd.Env = toolEnv(node, dir, true)
		b, err := cmd.Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(b))
	}
	v := check(node)
	return v, semver.Compare(v, "v22.14.0") >= 0 && check(filepath.Join(filepath.Dir(node), "npm")) != ""
}
func Runtime(ctx context.Context, root string) (string, string) {
	system, _ := exec.LookPath("node")
	for _, node := range []string{system, filepath.Join(root, "runtime", nodeVersion, "bin", "node")} {
		if v, ok := probe(ctx, node, root); ok {
			return node, v
		}
	}
	return "", ""
}
func installNode(ctx context.Context, root, tmp string) (string, error) {
	arch := runtime.GOARCH
	if b, _ := exec.CommandContext(ctx, "/usr/sbin/sysctl", "-n", "sysctl.proc_translated").Output(); strings.TrimSpace(string(b)) == "1" {
		arch = "arm64"
	}
	hash := "5ed4db0fcf1eaf84d91ad12462631d73bf4576c1377e192d222e48026a902640"
	if arch == "amd64" {
		arch = "x64"
		hash = "5ea50c9d6dea3dfa3abb66b2656f7a4e1c8cef23432b558d45fb538c7b5dedce"
	}
	base := "node-v" + nodeVersion + "-darwin-" + arch
	archive := filepath.Join(tmp, "node.tgz")
	f, err := os.Create(archive)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	err = download(ctx, "https://nodejs.org/dist/v"+nodeVersion+"/"+base+".tar.gz", io.MultiWriter(h, f), 100<<20)
	f.Close()
	if err != nil {
		return "", err
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != hash {
		return "", errors.New("内置 Node.js 校验失败")
	}
	if err = exec.CommandContext(ctx, "/usr/bin/tar", "-xzf", archive, "-C", tmp).Run(); err != nil {
		return "", err
	}
	dest := filepath.Join(root, "runtime", nodeVersion)
	if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		return "", err
	}
	if _, ok := probe(ctx, filepath.Join(tmp, base, "bin/node"), tmp); !ok {
		return "", errors.New("内置 Node.js 无法启动")
	}
	if err = os.Rename(filepath.Join(tmp, base), dest); err != nil {
		return "", err
	}
	return filepath.Join(dest, "bin/node"), nil
}
func installed(root, node, v string) Tool {
	return Tool{node, filepath.Join(root, "tools", v, "node_modules/mogu-build/dist/cli.js"), v}
}
func Current(root, node string) Tool {
	b, _ := os.ReadFile(filepath.Join(root, "active"))
	if !versionPattern.Match(b) || node == "" {
		return Tool{}
	}
	t := installed(root, node, string(b))
	if _, err := os.Stat(t.CLI); err != nil {
		return Tool{}
	}
	return t
}

// Linked discovers the CLI installed alongside this Node, never a workspace binary.
func Linked(node string) Tool {
	if !filepath.IsAbs(node) {
		return Tool{}
	}
	cli, err := filepath.EvalSymlinks(filepath.Join(filepath.Dir(node), "mogu-build"))
	if err != nil || filepath.Base(cli) != "cli.js" || filepath.Base(filepath.Dir(cli)) != "dist" {
		return Tool{}
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(filepath.Dir(cli)), "package.json"))
	var pkg struct {
		Name, Version string
		Bin           map[string]string
	}
	if err != nil || json.Unmarshal(data, &pkg) != nil || pkg.Name != "mogu-build" || pkg.Bin["mogu-build"] != "dist/cli.js" || !versionPattern.MatchString(pkg.Version) {
		return Tool{}
	}
	return Tool{node, cli, pkg.Version}
}

func Hello(ctx context.Context, t Tool) (Event, error) {
	e, err := t.Run(ctx, map[string]any{"method": "hello"}, nil)
	if err != nil || e.Version != t.Version || !slices.Contains(e.Capabilities, "configure") || !slices.Contains(e.Capabilities, "status") || len(e.Items) == 0 {
		return Event{}, errors.New("此版本尚不支持发布中心图形协议，请升级 mogu-build")
	}
	return e, nil
}
func Install(ctx context.Context, root string, p Package) (Tool, error) {
	installLock.Lock()
	defer installLock.Unlock()
	if runtime.GOOS != "darwin" || !versionPattern.MatchString(p.Version) {
		return Tool{}, errors.New("不支持的系统或版本")
	}
	tmp, err := os.MkdirTemp(root, ".install-")
	if err != nil {
		return Tool{}, err
	}
	defer os.RemoveAll(tmp)
	node, _ := Runtime(ctx, root)
	if node == "" {
		node, err = installNode(ctx, root, tmp)
		if err != nil {
			return Tool{}, err
		}
	}
	archive := filepath.Join(tmp, "package.tgz")
	f, err := os.Create(archive)
	if err != nil {
		return Tool{}, err
	}
	h := sha512.New()
	err = download(ctx, p.Dist.Tarball, io.MultiWriter(f, h), 32<<20)
	f.Close()
	if err != nil {
		return Tool{}, err
	}
	if "sha512-"+base64.StdEncoding.EncodeToString(h.Sum(nil)) != p.Dist.Integrity {
		return Tool{}, errors.New("安装包完整性校验失败")
	}
	stage := filepath.Join(tmp, "stage")
	if err = os.Mkdir(stage, 0700); err != nil {
		return Tool{}, err
	}
	cmd := exec.CommandContext(ctx, filepath.Join(filepath.Dir(node), "npm"), "install", "--prefix", stage, "--registry="+registry, "--ignore-scripts", "--no-audit", "--no-fund", "--no-save", "--no-package-lock", archive)
	cmd.Dir = stage
	cmd.Env = toolEnv(node, tmp, true)
	if err = cmd.Run(); err != nil {
		return Tool{}, fmt.Errorf("匿名安装失败，请检查私服和依赖下载权限 (%w)", err)
	}
	t := installed(root, node, p.Version)
	trial := Tool{node, filepath.Join(stage, "node_modules/mogu-build/dist/cli.js"), p.Version}
	if p.Version != "1.0.1" {
		if _, err = Hello(ctx, trial); err != nil {
			return Tool{}, err
		}
	}
	if _, err = trial.Run(ctx, map[string]any{"method": "config"}, nil); err != nil {
		return Tool{}, err
	}
	dest := filepath.Join(root, "tools", p.Version)
	if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		return Tool{}, err
	}
	if err = os.Rename(stage, dest); err != nil {
		return Tool{}, err
	}
	file := filepath.Join(tmp, "active")
	if err = os.WriteFile(file, []byte(p.Version), 0600); err == nil {
		err = os.Rename(file, filepath.Join(root, "active"))
	}
	if err != nil {
		os.RemoveAll(dest)
		return Tool{}, err
	}
	return t, nil
}
