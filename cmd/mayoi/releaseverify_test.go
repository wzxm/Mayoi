package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	rc "mayoi/internal/releasecenter"
)

func TestReleaseBuildShowsRepositoryNames(t *testing.T) {
	original := []rc.Item{{ID: "microapp", Name: "主应用"}, {ID: "bff", Name: "bff"}, {ID: "editor", Name: "编辑器"}, {ID: "agent", Name: "agent"}, {ID: "server", Name: "server"}, {ID: "graph", Name: "图元库"}, {ID: "applet", Name: "小程序"}}
	want := []string{"portal-apaas-microapp", "portal-apaas-console-bff", "portal-microapp-moguv-pro", "agent-web-portal", "moguv-weblogic-server", "mogu-graph-factory", "portal-apaas-applet"}
	for i, it := range releaseBuildProjects(original) {
		if it.Name != want[i] || it.ID != original[i].ID {
			t.Fatalf("wrong label or operation ID: %+v", it)
		}
	}
	if original[1].Name != "bff" {
		t.Fatal("mutated the operation list")
	}
}

func TestReleaseCancelledIsNotAnErrorBanner(t *testing.T) {
	if !releaseWasCancelled(true, errors.New("未确认，已停止")) ||
		releaseWasCancelled(true, errors.New("工具连接中断")) ||
		releaseWasCancelled(false, errors.New("预发布权限不足")) {
		t.Fatal("normal cancellation must be silent, but real errors must remain visible")
	}
}

func TestReleaseVerificationGroupsAndHidesKeySamples(t *testing.T) {
	raw := "pre portal-apaas-microapp v26 ja-JP 译文差异 4377 个，示例 404.goBackHome, AIMonitor.actual\n" +
		"pre portal-apaas-console-bff v20 en-US 译文差异 327 个，示例 menu.basicConfig.certificates"
	v := newReleaseVerification("pre", rc.Event{Status: "FAILURE"}, errors.New(raw))
	if v.ok || len(v.items) != 2 || v.items[0].Version != 26 || len(v.details) != 0 {
		t.Fatalf("unexpected report: %+v", v)
	}
	hs := newHarness(t, false)
	r := &releaseCenter{verification: v}
	hs.a.releaseOpen = true
	hs.tt = ui.NewTester(func(c *ui.Context) {
		hs.a.pal = hs.a.applyTheme(c)
		hs.a.releaseDialog(c, r)
	}, 1000, 640)
	hs.settle()
	for _, text := range []string{"语言包校验结果", "校验未全部通过", "portal-apaas-microapp", "portal-apaas-console-bff", "ja-JP · 4377 条译文有差异", "en-US · 327 条译文有差异", "仅校验，未同步或发布"} {
		if !hs.tt.HasText(text) {
			t.Fatalf("missing %q: %v", text, hs.tt.Texts())
		}
	}
	if hs.tt.HasText("404.goBackHome") {
		t.Fatal("key samples must be hidden initially")
	}
	hs.shot("release-verification")
	if err := hs.tt.Click("查看详情"); err != nil {
		t.Fatal(err)
	}
	hs.settle()
	if !strings.Contains(strings.Join(hs.tt.Texts(), "\n"), "404.goBackHome") {
		t.Fatal("show detail did not expand samples")
	}
	if err := hs.tt.Click("返回同步"); err != nil || r.verification != nil {
		t.Fatalf("could not return to sync: %v", err)
	}
}

func TestReleaseVerificationStructuredResult(t *testing.T) {
	fail := false
	issue := "pre portal-apaas-microapp v26 ja-JP 译文差异 1 个，示例 demo"
	v := newReleaseVerification("pre", rc.Event{Status: "FAILURE", Verification: []rc.VerificationItem{
		{Env: "pre", Code: "portal-apaas-microapp", Version: 26, Verified: &fail, Issue: issue},
	}}, errors.New(issue+"\n另一条异常"))
	if len(v.items) != 1 || len(v.details) != 1 || v.details[0] != "另一条异常" {
		t.Fatalf("structured and raw issues were duplicated: %+v", v)
	}
}
