package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	rc "mayoi/internal/releasecenter"
	"mayoi/locales"
)

const releaseBuildPromptFixture = `缺失标签将从对应远端 release 创建并推送。
microapp · portal-apaas-microapp_lcic_test
lcic · v4.5.13.1-lcic-RELEASE
IS_DELETE_MODULES = true
NPM = true
REMOTE_HOST = host-one
TAG_NAME_PROD = v4.5.13.1-lcic-RELEASE
GIT_ENVIRONMENT =` + " " + `

bff · portal-apaas-console-bff_lcic_test
lcic · v4.5.13.2-lcic-RELEASE
IS_DELETE_MODULES = true
NPM = true
REMOTE_HOST = host-two
TAG_NAME_PROD = v4.5.13.2-lcic-RELEASE
环境选择 = 测试环境

editor · portal-microapp-moguv-pro_lcic_test
lcic · v4.5.13.1-lcic-RELEASE
IS_DELETE_MODULES = true
NPM = true
IS_DELETE_LOCK = false
REMOTE_HOST = host-one
TAG_NAME_PROD = v4.5.13.1-lcic-RELEASE

agent · agent-web-portal_lcic_test
lcic · v4.5.13.1-lcic-RELEASE
IS_DELETE_MODULES = true
NPM = true
REMOTE_HOST = host-one
TAG_NAME_PROD = v4.5.13.1-lcic-RELEASE`

func TestReleaseBuildReviewParse(t *testing.T) {
	for _, tt := range []struct {
		text, env, ref string
		jobs           int
	}{
		{releaseBuildPromptFixture, "lcic", "v4.5.13.1-lcic-RELEASE", 4},
		{"预发布构建\ngraph · graph_job\npre · pre\nIS_DELETE_MODULES = false\nAPAAS_ENV_E = pre", "pre", "pre", 1},
		{"确认提交以下生产构建？\nagent · agent_job\nprod · release\nIS_DELETE_MODULES = false\nDEPLOY_ENV_E = prod", "prod", "release", 1},
	} {
		got := parseReleaseBuildReview(rc.Event{Event: "confirmationRequired", Text: tt.text})
		if got == nil || got.env != tt.env || len(got.jobs) != tt.jobs || got.jobs[0].ref != tt.ref {
			t.Fatalf("wrong plan for %s: %+v", tt.env, got)
		}
		if tt.env == "lcic" && (got.jobs[1].ref != "v4.5.13.2-lcic-RELEASE" ||
			got.jobs[0].params[4] != (releaseBuildParam{"GIT_ENVIRONMENT", ""})) {
			t.Fatalf("lost project override or empty parameter: %+v", got.jobs)
		}
	}
	for _, raw := range []string{
		"生产 · 七牛云 index.html\npublish\noption = true",
		releaseBuildPromptFixture + "\n额外警告",
		releaseBuildPromptFixture + "\nIS_DELETE_MODULES = false",
		strings.Replace(releaseBuildPromptFixture, "lcic · ", "prod · ", 1),
	} {
		if parseReleaseBuildReview(rc.Event{Event: "confirmationRequired", Text: raw}) != nil {
			t.Fatal("must retain raw confirmation for unknown or malformed bridge text:", raw)
		}
	}
}

func TestReleaseBuildReviewLayoutAndCancel(t *testing.T) {
	hs := newHarness(t, false)
	answers := make(chan rc.Answer, 1)
	r := &releaseCenter{
		answer: answers,
		prompt: rc.Event{Event: "confirmationRequired", PromptID: "fixture", Text: releaseBuildPromptFixture},
	}
	hs.a.releaseOpen = true
	hs.tt = ui.NewTester(func(c *ui.Context) {
		hs.a.pal = hs.a.applyTheme(c)
		hs.a.releaseDialog(c, r)
	}, 1100, 750)
	hs.settle()
	for _, label := range []string{
		"确认项目构建", "LCIC", "4 个项目 · 确认后提交 Jenkins", "Git 标签",
		"portal-apaas-microapp", "portal-apaas-console-bff", "agent-web-portal", "portal-microapp-moguv-pro",
		"v4.5.13.2-lcic-RELEASE", "清理 node_modules", "语言库 · 测试环境", "确认提交构建",
	} {
		if label == "语言库 · 测试环境" || label == "清理 node_modules" {
			if strings.Contains(strings.Join(hs.tt.Texts(), "\n"), label) {
				continue
			}
		}
		if !hs.tt.HasText(label) {
			t.Fatalf("missing %q: %v", label, hs.tt.Texts())
		}
	}
	if hs.tt.HasText("REMOTE_HOST") {
		t.Fatal("raw parameters should start collapsed")
	}
	hs.shot("release-build-review")
	if err := hs.tt.Click("查看参数"); err != nil {
		t.Fatal(err)
	}
	hs.settle()
	for _, label := range []string{"REMOTE_HOST", "host-one", "GIT_ENVIRONMENT", "（空）", "portal-apaas-microapp_lcic_test"} {
		if !hs.tt.HasText(label) {
			t.Fatalf("missing expanded parameter %q: %v", label, hs.tt.Texts())
		}
	}
	hs.shot("release-build-review-expanded")
	if err := hs.tt.Click("收起参数"); err != nil {
		t.Fatal(err)
	}
	hs.settle()
	hs.tt.SetSize(510, 470)
	hs.settle()
	hs.shot("release-build-review-compact")
	select {
	case <-answers:
		t.Fatal("opening or closing details submitted the build")
	default:
	}
	if err := hs.tt.Click(locales.ButtonCancel()); err != nil {
		t.Fatal(err)
	}
	if ans := <-answers; ans.Approved || r.buildReviewDetails != "" {
		t.Fatal("cancel must decline and reset disclosure")
	}
}
