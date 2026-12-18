package main

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	rc "mayoi/internal/releasecenter"
	"mayoi/locales"
)

type credentialForm struct{ group, user, secret, key string }

func releaseMatch(q string) bool {
	q = strings.ToLower(strings.TrimSpace(q))
	return q != "" && strings.Contains(strings.ToLower(locales.PrefSectionRelease()+" 发布中心 mogu-build jenkins 凭证 语言库 node.js"), q)
}
func releaseCard(c *ui.Context, p *palette, key, title string, body func()) {
	ui.Column(c.Key(key)).FillWidth().Shrink(0).Background(p.text.Alpha(.025)).Radius(9).Border(1, p.border).Padding(16).Gap(12).Children(func() {
		ui.Text(c.Key("title"), title).FontSize(14).FontWeight(600).TextColor(p.text)
		body()
	})
}
func releaseInput(c *ui.Context, k, label string, v *string, hidden bool) {
	ui.Row(c.Key(k)).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c.Key("label"), label).Width(96).FontSize(12)
		in := ui.TextInput(c.Key("input"), v).Grow(1).MinWidth(0).Label(label).FontSize(13)
		if hidden {
			in.Password()
		}
	})
}
func (r *releaseCenter) messages(c *ui.Context, p *palette) {
	for i, msg := range []string{r.progress, r.notice, r.checkError, r.historyError} {
		if msg != "" {
			ui.Text(c.Key(i), msg).FontSize(12).TextColor(p.muted).Selectable()
		}
	}
}
func (r *releaseCenter) tools(c *ui.Context, p *palette) {
	releaseCard(c, p, "tools", "工具管理", func() {
		ui.Row(c.Key("version")).AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
			version := "未安装"
			if r.tool.Version != "" {
				version = "v" + r.tool.Version
				if r.tool.CLI != "" && !strings.HasPrefix(r.tool.CLI, r.root+"/") {
					version += " · 本机安装"
				}
			}
			ui.Text(c.Key("current"), "mogu-build    "+version).Grow(1).FontSize(13)
			if rc.Newer(r.latest.Version, r.tool.Version) {
				label := "升级至 "
				if r.tool.Version == "" {
					label = "安装 "
				}
				if ui.Button(c.Key("install"), label+r.latest.Version).Disabled(r.busy).Clicked() {
					r.install()
				}
			}
			if ui.Button(c.Key("check"), "检查更新").Disabled(r.checking || r.busy).Clicked() {
				r.checked = time.Time{}
				r.refresh(true)
			}
		})
		node := r.node
		if node == "" {
			node = "安装工具时自动准备独立环境"
		}
		ui.Text(c.Key("node"), "Node.js    "+node).FontSize(12).TextColor(p.muted)
		if r.tool.Version == "1.0.1" {
			ui.Text(c.Key("old"), "当前版本仅支持查看凭证状态，图形操作需要支持新版协议的工具。").FontSize(12)
		}
	})
}
func (w *prefsWindow) releasePane(c *ui.Context) {
	r := w.m.releaseManager()
	p := w.pal
	if r.checked.IsZero() && !r.checking && r.checkError == "" {
		r.refresh(true)
	}
	w.head(c, "release-head", iconRelease, locales.PrefSectionRelease(), func() {
		ui.Text(c.Key("user"), "本机用户").FontSize(12).TextColor(p.muted)
		if w.first(ui.Button(c.Key("refresh"), "刷新状态")).Disabled(r.busy).Clicked() {
			r.refresh(false)
		}
	})
	ui.Scroll(c.Key("release-settings-" + w.releaseForm.group)).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c.Key("fields")).FillWidth().Padding(20, 28).Gap(14).Children(func() {
			r.messages(c, p)
			if w.releaseForm.group != "" && len(r.hello.Items) > 0 {
				w.editCredential(c, r)
			}
			r.tools(c, p)
			if len(r.accounts) == 0 {
				return
			}
			ui.Text(c.Key("info"), "已配置表示本机已有凭证。实际权限取决于对应站点和项目。").FontSize(12).TextColor(p.muted)
			for i, title := range []string{"Jenkins 凭证", "多语言同步凭证"} {
				releaseCard(c, p, title, title, func() {
					for _, item := range r.accounts {
						if (item.ID == "build" || item.ID == "publish") != (i == 0) {
							continue
						}
						ui.Row(c.Key(item.ID)).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
							ui.Text(c.Key("name"), accountName(item.ID)).Grow(1).FontSize(13)
							status := item.Status
							if item.Source != "" {
								status += " · " + item.Source
							}
							ui.Text(c.Key("status"), status).FontSize(12).TextColor(p.muted)
							label := "配置"
							if item.Status == "已配置" {
								label = "修改"
							}
							if ui.Button(c.Key("edit"), label).Disabled(r.busy || len(r.hello.Items) == 0).Clicked() {
								w.releaseForm = credentialForm{group: item.ID}
							}
						})
					}
				})
			}
		})
	})
}
func accountName(group string) string {
	return map[string]string{"build": "项目构建", "publish": "项目发布", "test": "测试环境 · Test", "pre": "预发布 · Pre", "prod": "生产环境 · Prod"}[group]
}
func (w *prefsWindow) editCredential(c *ui.Context, r *releaseCenter) {
	f := &w.releaseForm
	releaseCard(c, w.pal, "edit-"+f.group, accountName(f.group), func() {
		action := "保存"
		if f.group == "build" || f.group == "publish" {
			releaseInput(c, "user", "用户名", &f.user, false)
			releaseInput(c, "token", "API Token", &f.secret, true)
			action = "验证并保存"
		} else {
			releaseInput(c, "mobile", "手机号", &f.user, true)
			releaseInput(c, "password", "密码", &f.secret, true)
			releaseInput(c, "key", "AES Key", &f.key, true)
		}
		ui.Text(c.Key("hint"), "密钥保存到 macOS 钥匙串。环境变量优先于钥匙串。").FontSize(12).TextColor(w.pal.muted)
		ui.Row(c.Key("actions")).Gap(8).Justify(ui.End).Children(func() {
			if ui.Button(c.Key("cancel"), "取消").Clicked() {
				*f = credentialForm{}
			}
			if ui.Button(c.Key("save"), action).Disabled(r.busy || f.user == "" || f.secret == "" || (action == "保存" && f.key == "")).Clicked() {
				r.start("configure", "", map[string]any{"group": f.group, "user": strings.TrimSpace(f.user), "secret": f.secret, "key": f.key})
				*f = credentialForm{}
			}
		})
	})
}
