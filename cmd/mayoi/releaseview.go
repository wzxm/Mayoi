package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	rc "mayoi/internal/releasecenter"
	"mayoi/locales"
)

type releaseForm struct {
	page, env                                                  int
	selected                                                   [3]map[string]bool
	tag, overrides, note                                       string
	clean, lock, legacy, prodLanguage, bacheng, all, pre, prod bool
}

var releasePages = []string{"语言同步", "项目构建", "生产发布", "操作记录"}

var releaseSections = []struct{ title, detail string }{
	{"多语言同步", "以 Test 为来源，选择目标环境和应用。同步前可先预览差异。"},
	{"项目构建", "选择环境和项目，预览构建参数后再提交 Jenkins。"},
	{"生产入口页发布", "仅发布七牛云上的 index.html，不触发 Jenkins 构建。"},
	{"操作记录", "查看任务状态、Jenkins 构建和本地报告。"},
}

func (a *app) releaseView(c *ui.Context) {
	if !a.releaseOpen {
		return
	}
	var r *releaseCenter
	if h, ok := a.host.(*desktop); ok {
		r = h.m.releaseManager()
	}
	a.releaseDialog(c, r)
}

func (a *app) releaseDialog(c *ui.Context, r *releaseCenter) {
	p := a.pal
	w, h := c.Size()
	ui.Overlay(c.Key("release-center"), func() {
		back := a.dialogBack(c).Justify(ui.Center).Background(dialogDim(1))
		back.Children(func() {
			box := a.floating(c, ui.Column(c.Key("release-panel")).Size(min(820, w*.94), min(660, h*.9)).Radius(14).Clip(), true).
				Role(ui.RoleDialog).Label(locales.PrefSectionRelease())
			box.Children(func() {
				ui.Row(c.Key("header")).Padding(16, 22).Gap(12).AlignItems(ui.Center).Shrink(0).
					BorderWidth(0, 0, 1, 0).BorderColor(p.border).Children(func() {
					ui.Box(c.Key("badge")).Size(36, 36).Shrink(0).Radius(10).Background(p.accent.Alpha(.13)).Center().Children(func() {
						ui.Icon(c, iconRelease).FontSize(19).TextColor(p.accent)
					})
					ui.Text(c.Key("title"), locales.PrefSectionRelease()).FontSize(20).FontWeight(650).TextColor(p.text).SingleLine().Grow(1).MinWidth(0)
					if r != nil && w >= 535 && r.tool.Version != "" {
						ui.Text(c.Key("tool-version"), "mogu-build v"+r.tool.Version).FontSize(11).TextColor(p.muted).
							Padding(4, 8).Radius(6).Background(p.text.Alpha(.06))
					}
					if r != nil && a.iconButton(c, iconSettings, locales.PrefSectionRelease()+"设置", false).Clicked() {
						a.host.showSettings(releaseSection, "")
					}
					if a.iconButton(c, iconX, locales.CloseEsc(), false).AutoFocus().Clicked() {
						a.releaseOpen = false
					}
				})
				if r != nil {
					a.drawRelease(c, r)
				}
			})
			if back.OverlayShortcut(0, ui.KeyEscape) {
				a.releaseOpen = false
			}
		})
	})
}

func (a *app) drawRelease(c *ui.Context, r *releaseCenter) {
	if r.answer != nil {
		a.releaseConfirmation(c, r)
		return
	}
	if r.verification != nil {
		a.releaseVerificationView(c, r.verification, func() { r.verification = nil })
		return
	}
	f := &r.form
	p := a.pal
	ui.Row(c.Key("actions")).Gap(10).Padding(10, 22).Wrap().AlignItems(ui.Center).Shrink(0).
		BorderWidth(0, 0, 1, 0).BorderColor(p.border).Children(func() {
		ui.Segmented(c.Key("pages"), &f.page, releasePages...)
		ui.Box(c.Key("space")).Grow(1)
		if rc.Newer(r.latest.Version, r.tool.Version) && r.tool.Version != "" {
			if ui.Button(c.Key("new-version"), "有新版本 · "+r.latest.Version).FontSize(11).Clicked() {
				a.host.showSettings(releaseSection, "")
			}
		}
	})
	ui.Scroll(c.Key(fmt.Sprint("release-", f.page, r.prompt.PromptID))).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c.Key("release-body")).FillWidth().Padding(20, 22).Gap(16).Children(func() {
			section := releaseSections[f.page]
			ui.Column(c.Key("intro")).FillWidth().Gap(5).Children(func() {
				ui.Text(c.Key("heading"), section.title).FontSize(16).FontWeight(600).TextColor(p.text)
				ui.Text(c.Key("hint"), section.detail).FontSize(12).TextColor(p.muted)
			})
			a.releaseStatuses(c, r)
			if f.page == 3 {
				a.releaseHistory(c, r)
				return
			}
			if len(r.hello.Items) == 0 {
				r.tools(c, p)
				return
			}
			if r.busy {
				return
			}
			if f.page == 0 {
				a.releaseLanguage(c, r)
				return
			}
			if f.page == 1 {
				a.releaseBuild(c, r)
				return
			}
			items := []rc.Item{}
			for _, id := range r.hello.Publish {
				items = append(items, rc.Item{ID: id, Name: "portal-apaas-" + id})
			}
			names := f.choose(c, p, "生产发布 · 七牛云 index.html", items)
			if !a.missingCredentials(c, r, "publish") {
				releaseAction(c, "预览发布", len(names) == 0, func() {
					r.start("publish", "prod", map[string]any{"projects": names})
				})
			}
		})
	})
}
func (a *app) missingCredentials(c *ui.Context, r *releaseCenter, groups ...string) bool {
	missing := false
	for _, g := range groups {
		if slices.ContainsFunc(r.accounts, func(i rc.Item) bool { return i.ID == g && i.Status == "已配置" }) {
			continue
		}
		missing = true
		if ui.Button(c.Key("missing-"+g), "配置"+accountName(g)+"凭证").Clicked() {
			a.host.showSettings(releaseSection, g)
		}
	}
	return missing
}
func (f *releaseForm) choose(c *ui.Context, p *palette, title string, items []rc.Item) []string {
	if f.selected[f.page] == nil {
		f.selected[f.page] = map[string]bool{}
	}
	chosen := f.selected[f.page]
	names := []string{}
	releaseCard(c, p, "selection", title, func() {
		ui.Row(c.Key("choices")).Wrap().Gap(14).Children(func() {
			for _, item := range items {
				on := chosen[item.ID]
				ui.Checkbox(c.Key(item.ID), &on, item.Name).MinWidth(155)
				chosen[item.ID] = on
				if on {
					names = append(names, item.ID)
				}
			}
		})
	})
	return names
}
func (a *app) releaseBuild(c *ui.Context, r *releaseCenter) {
	f := &r.form
	ui.Row(c.Key("environment")).Gap(10).Wrap().AlignItems(ui.Center).Children(func() {
		ui.Text(c.Key("environment-label"), "构建环境").FontSize(12).TextColor(a.pal.muted)
		ui.Segmented(c.Key("env"), &f.env, "LCIC", "预发布", "生产环境")
	})
	env := []string{"lcic", "pre", "prod"}[f.env]
	names := f.choose(c, a.pal, "构建项目", releaseBuildProjects(r.hello.Items))
	opts := map[string]any{}
	releaseCard(c, a.pal, "options", "构建参数", func() {
		if env == "lcic" {
			releaseInput(c, "tag", "统一版本", &f.tag, false)
			releaseInput(c, "override", "项目例外", &f.overrides, false)
			ui.Text(c.Key("example"), "例如 v4.5.13.0-lcic-RELEASE。例外填写 bff=v4.5.13.1-lcic-RELEASE，多项以空格分隔。").FontSize(12).TextColor(a.pal.muted)
			opts["tag"] = strings.TrimSpace(f.tag)
			opts["override"] = strings.Fields(f.overrides)
			if slices.Contains(names, "bff") {
				ui.Checkbox(c.Key("prodLang"), &f.prodLanguage, "BFF 使用生产语言库（默认测试）")
				if f.prodLanguage {
					opts["i18n"] = "prod"
				}
			}
			if slices.Contains(names, "microapp") {
				ui.Checkbox(c.Key("bacheng"), &f.bacheng, "主应用使用巴城环境")
				if f.bacheng {
					opts["variant"] = "bacheng"
				}
			}
		} else if slices.ContainsFunc(names, func(id string) bool { return slices.Contains(r.hello.Legacy, id) }) {
			ui.Checkbox(c.Key("legacy"), &f.legacy, "使用旧版构建模式")
			opts["legacy"] = f.legacy
		}
		ui.Checkbox(c.Key("clean"), &f.clean, "清理 node_modules")
		opts["clean"] = f.clean
		if f.clean && slices.Contains(names, "editor") {
			ui.Checkbox(c.Key("lock"), &f.lock, "同时清理编辑器锁文件")
			opts["lock"] = f.lock
		}
	})
	if !a.missingCredentials(c, r, "build") {
		releaseAction(c, "预览构建", len(names) == 0, func() {
			r.start("build", env, map[string]any{"projects": names, "options": opts})
		})
	}
}
func (a *app) releaseLanguage(c *ui.Context, r *releaseCenter) {
	f := &r.form
	targets := []string{}
	names := []string{}
	releaseCard(c, a.pal, "scope", "同步来源 · Test", func() {
		ui.Row(c.Key("targets")).Gap(15).Wrap().Children(func() {
			ui.Checkbox(c.Key("pre"), &f.pre, "预发布 Pre")
			ui.Checkbox(c.Key("prod"), &f.prod, "生产环境 Prod")
			ui.Checkbox(c.Key("all"), &f.all, "全部前端应用")
		})
		if f.pre {
			targets = append(targets, "pre")
		}
		if f.prod {
			targets = append(targets, "prod")
		}
		releaseInput(c, "note", "发布说明", &f.note, false)
	})
	if a.missingCredentials(c, r, append([]string{"test"}, targets...)...) {
		return
	}
	if !f.all {
		if ui.Button(c.Key("apps"), "获取应用列表").Clicked() {
			r.start("apps", "", map[string]any{})
		}
		if len(r.apps) > 0 {
			names = f.choose(c, a.pal, "选择应用", r.apps)
		}
	}
	ui.Row(c.Key("actions")).Gap(8).Wrap().Justify(ui.End).Children(func() {
		disabled := len(targets) == 0 || (!f.all && len(names) == 0)
		run := func(method string) {
			r.start(method, strings.Join(targets, ","), map[string]any{"projects": names, "all": f.all, "note": f.note})
		}
		if ui.Button(c.Key("verify"), "仅校验").Disabled(disabled).Clicked() {
			run("verify")
		}
		if ui.PrimaryButton(c.Key("sync"), "预览同步差异").Disabled(disabled).Clicked() {
			run("sync")
		}
	})
}
func releaseAction(c *ui.Context, label string, disabled bool, run func()) {
	ui.Row(c.Key("preview-action")).Justify(ui.End).Children(func() {
		if ui.PrimaryButton(c.Key("preview"), label).MinWidth(104).Disabled(disabled).Clicked() {
			run()
		}
	})
}

func (a *app) releaseStatuses(c *ui.Context, r *releaseCenter) {
	p := a.pal
	for i, msg := range []string{r.progress, r.notice, r.checkError, r.historyError} {
		if msg == "" {
			continue
		}
		col, icon := p.dangerFg, iconInfo
		if i == 0 {
			col, icon = p.accent, iconRefresh
		}
		ui.Row(c.Key(fmt.Sprintf("release-status-%d", i))).FillWidth().Gap(8).Padding(9, 11).Radius(8).
			AlignItems(ui.Center).Background(col.Alpha(.08)).Children(func() {
			ui.Icon(c.Key("icon"), icon).Shrink(0).FontSize(14).TextColor(col)
			ui.Text(c.Key("message"), msg).FontSize(12).TextColor(p.text).Grow(1).MinWidth(0).Selectable()
		})
	}
}

// Use repository names in the view without changing the bridge's operation IDs.
// The fallbacks also cover installed tools that still send short labels.
func releaseBuildProjects(items []rc.Item) []rc.Item {
	projects := slices.Clone(items)
	known := map[string]string{
		"microapp": "portal-apaas-microapp", "bff": "portal-apaas-console-bff",
		"editor": "portal-microapp-moguv-pro", "agent": "agent-web-portal",
		"server": "moguv-weblogic-server", "graph": "mogu-graph-factory",
		"applet": "portal-apaas-applet",
	}
	for i := range projects {
		if name := known[projects[i].ID]; name != "" && !strings.Contains(projects[i].Name, "-") {
			projects[i].Name = name
		}
	}
	return projects
}
