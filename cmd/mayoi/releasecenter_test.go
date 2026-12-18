package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	rc "mayoi/internal/releasecenter"
	"mayoi/locales"
)

func TestReleaseCenterSettings(t *testing.T) {
	if hostOS != "darwin" {
		t.Skip()
	}
	locale := i18n.Locale()
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return locale }) })
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	ph := newPrefsHarness(t)
	r := &releaseCenter{m: ph.m, root: t.TempDir(), checked: time.Now(), node: "v22.22.0", tool: rc.Tool{Version: "1.1.0"}, hello: rc.Event{Items: []rc.Item{{ID: "microapp", Name: "主应用"}, {ID: "bff", Name: "BFF"}}}}
	for _, id := range []string{"build", "publish", "test", "pre", "prod"} {
		r.accounts = append(r.accounts, rc.Item{ID: id, Status: "已配置", Source: "钥匙串"})
	}
	r.accounts[1].Status = "未配置"
	r.accounts[1].Source = ""
	r.accounts[4].Status = "未配置"
	r.accounts[4].Source = ""
	ph.m.release = r
	ph.w.section = releaseSection
	ph.w.folder = "example"
	ph.pt.SetDark(false)
	ph.frames()
	if ph.w.folder != "" || !ph.pt.HasText("项目构建") || !ph.pt.HasText("生产环境 · Prod") {
		t.Fatal(ph.pt.Texts())
	}
	ph.shot("release-settings")
	ph.w.releaseForm = credentialForm{group: "publish"}
	ph.frames()
	if !ph.pt.HasText("API Token") {
		t.Fatal(ph.pt.Texts())
	}
	if err := ph.pt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	ph.frames()
	if ph.w.releaseForm.group != "" {
		t.Fatal("credential draft retained")
	}
	ph.w.query = "Jenkins"
	ph.frames()
	if !ph.pt.HasText(locales.PrefSectionRelease() + " · mogu-build") {
		t.Fatal(ph.pt.Texts())
	}
	r.form.page = 1
	r.form.env = 1
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Background(ph.a.pal.editor).Children(func() { ph.a.drawRelease(c, r) })
	}, 780, 560)
	tt.SetDark(true)
	for range 5 {
		step(tt)
	}
	if !tt.HasText("预览构建") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("portal-apaas-microapp"); err != nil {
		t.Fatal(err)
	}
	step(tt)
	if !r.form.selected[1]["microapp"] {
		t.Fatal("selection lost")
	}
	ph.tt = tt
	ph.harness.shot("release-build")
}
func TestReleaseCenterHistory(t *testing.T) {
	r := &releaseCenter{root: t.TempDir(), m: &mayoi{}}
	r.record(releaseRecord{Batch: 1, Task: rc.Task{Queue: "7", Status: "QUEUED"}})
	r.record(releaseRecord{Batch: 1, Task: rc.Task{Status: "FAILURE"}})
	r.finishBatches()
	if r.history[0].Notified {
		t.Fatal("premature completion")
	}
	r.history[1].Task.Status = "SUCCESS"
	r.finishBatches()
	if !r.history[0].Notified || !r.history[1].Notified {
		t.Fatal("batch not completed")
	}
	info, err := os.Stat(filepath.Join(r.root, "history.json"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal(err)
	}
}
func TestReleaseCenterDialog(t *testing.T) {
	if hostOS != "darwin" {
		t.Skip()
	}
	hs, editor := editHarness(t, "demo.go", "package demo\n")
	tab := hs.a.activeTab()
	column := hs.a.column()
	count := len(column.tabs)
	for i := 0; i < 2; i++ {
		hs.a.run("view.releaseCenter")
		hs.settle()
		if !hs.a.releaseActive() || !hs.tt.HasText(locales.PrefSectionRelease()) {
			t.Fatal("release dialog did not open")
		}
		if hs.a.activeTab() != tab || len(column.tabs) != count {
			t.Fatal("release dialog created or switched an editor tab")
		}
		if i == 0 {
			hs.key(0, ui.KeyEscape)
		} else {
			if err := hs.tt.Click(locales.CloseEsc()); err != nil {
				t.Fatal(err)
			}
			hs.settle()
		}
		if hs.a.releaseActive() || hs.a.activeEditor() != editor {
			t.Fatal("closing the dialog did not return to the same editor")
		}
	}
}

func TestReleaseCenterDialogLayout(t *testing.T) {
	if hostOS != "darwin" {
		t.Skip()
	}
	for _, dark := range []bool{false, true} {
		hs := newHarness(t, dark)
		r := &releaseCenter{
			tool:     rc.Tool{Version: "1.1.0"},
			hello:    rc.Event{Items: []rc.Item{{ID: "microapp", Name: "主应用"}, {ID: "bff", Name: "Console BFF"}, {ID: "editor", Name: "编辑器"}}, Publish: []string{"microapp", "common", "console", "applet"}},
			accounts: []rc.Item{{ID: "build", Status: "已配置"}, {ID: "publish", Status: "已配置"}, {ID: "test", Status: "已配置"}},
		}
		r.form.page = 1
		hs.a.releaseOpen = true
		hs.tt = ui.NewTester(func(c *ui.Context) {
			hs.a.pal = hs.a.applyTheme(c)
			if hs.a.releaseOpen {
				hs.a.releaseDialog(c, r)
			}
		}, 1200, 760)
		hs.tt.SetDark(dark)
		hs.settle()
		if !hs.tt.HasText("构建参数") || !hs.tt.HasText("预览构建") {
			t.Fatal(hs.tt.Texts())
		}
		suffix := "light"
		if dark {
			suffix = "dark"
		}
		hs.shot("release-center-" + suffix)
		hs.tt.SetSize(480, 460)
		hs.settle()
		if err := hs.tt.Click("操作记录"); err != nil {
			t.Fatal(err)
		}
		hs.settle()
		if r.form.page != 3 || !hs.tt.HasText("还没有操作记录") {
			t.Fatal(hs.tt.Texts())
		}
		if _, ok := hs.tt.Find(locales.CloseEsc()); !ok {
			t.Fatal("close button missing at compact size")
		}
	}
}
