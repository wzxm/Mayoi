package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"mayoi/locales"

	rc "mayoi/internal/releasecenter"
)

var syncEnvironmentLine = regexp.MustCompile(`^(test|pre|prod)\s+新增 (\d+) · 修改 (\d+) · 草稿 (\d+) · 冲突 (\d+) · 阻断 (\d+) · 已发布 \d+ · 已校验 \d+ · 跳过 (.+)$`)

// Older mogu-build sends totals as text. Never infer per-project counts
// from them, and show the original prompt for any unrecognised format.
func syncPrompt(e rc.Event) *rc.SyncPreview {
	if e.Event != "confirmationRequired" {
		return nil
	}
	if e.Preview != nil && e.Preview.Kind == "language-sync" && len(e.Preview.Environments) > 1 {
		return e.Preview
	}
	lines := strings.Split(strings.TrimSpace(e.Text), "\n")
	if len(lines) < 6 || !strings.HasPrefix(lines[0], "test → ") || !strings.HasPrefix(lines[len(lines)-1], "将发布来源和目标的全部所选草稿，含删除。") {
		return nil
	}
	p := &rc.SyncPreview{Kind: "language-sync"}
	for _, code := range strings.Split(lines[1], ",") {
		if code = strings.TrimSpace(code); code != "" {
			p.Projects = append(p.Projects, code)
		}
	}
	if len(p.Projects) == 0 {
		return nil
	}
	envs := append([]string{"test"}, strings.Split(strings.TrimPrefix(lines[0], "test → "), ",")...)
	endNote := len(lines) - 1 - len(envs)
	if endNote < 3 {
		return nil
	}
	p.Note = strings.Join(lines[2:endNote], "\n")
	for i, line := range lines[endNote : len(lines)-1] {
		m := syncEnvironmentLine.FindStringSubmatch(line)
		if len(m) != 8 || m[1] != strings.TrimSpace(envs[i]) {
			return nil
		}
		counts := [5]int{}
		for j := range counts {
			n, err := strconv.Atoi(m[j+2])
			if err != nil {
				return nil
			}
			counts[j] = n
		}
		env := rc.PreviewEnvironment{Env: m[1], ChangeCounts: rc.ChangeCounts{
			Added: counts[0], Modified: counts[1], Pending: counts[2], Conflicts: counts[3], Blockers: counts[4],
		}}
		if m[7] != "无" {
			env.Skipped = strings.Split(m[7], ", ")
		}
		p.Environments = append(p.Environments, env)
	}
	return p
}

func releaseEnvironment(code string) string {
	switch code {
	case "test":
		return "测试 Test"
	case "pre":
		return "预发布 Pre"
	case "prod":
		return "生产 Prod"
	default:
		return code
	}
}

func releaseProjectName(code string, apps []rc.Item) string {
	for _, app := range apps {
		if app.ID == code && app.Name != "" && app.Name != code {
			return app.Name
		}
	}
	switch code {
	case "portal-apaas-microapp":
		return "门户主应用"
	case "portal-apaas-console-bff":
		return "控制台"
	default:
		return ""
	}
}

func releaseTag(c *ui.Context, key, text string, color ui.Color) {
	ui.Text(c.Key(key), text).FontSize(11).FontWeight(600).TextColor(color).Padding(4, 8).Radius(6).Background(color.Alpha(.10)).Shrink(0)
}

func (a *app) releaseSyncPreview(c *ui.Context, r *releaseCenter, p *rc.SyncPreview) {
	pal := a.pal
	ui.Column(c.Key("preview-title")).Gap(7).FillWidth().Children(func() {
		ui.Text(c.Key("title"), "语言库同步预览").FontSize(19).TextColor(pal.text).FontWeight(650)
		ui.Row(c.Key("direction")).Gap(7).AlignItems(ui.Center).Wrap().Children(func() {
			releaseTag(c, "source", "测试 Test · 来源", pal.accent)
			ui.Text(c.Key("arrow"), "→").TextColor(pal.muted).FontSize(13)
			for _, e := range p.Environments {
				if e.Env == "test" {
					continue
				}
				color := pal.accent
				if e.Env == "prod" {
					color = pal.dangerFg
				}
				releaseTag(c, e.Env, releaseEnvironment(e.Env), color)
			}
		})
	})

	releaseCard(c, pal, "scope", fmt.Sprintf("同步范围 · %d 个应用", len(p.Projects)), func() {
		ui.Row(c.Key("projects")).Gap(7).Wrap().Children(func() {
			for _, code := range p.Projects {
				ui.Column(c.Key(code)).Gap(3).Padding(7, 10).MinWidth(155).Radius(7).Background(pal.editor).Border(1, pal.border).Children(func() {
					if name := releaseProjectName(code, r.apps); name != "" {
						ui.Text(c.Key("name"), name).FontSize(12).FontWeight(600).TextColor(pal.text)
					}
					ui.Text(c.Key("code"), code).FontSize(11).TextColor(pal.muted).Selectable()
				})
			}
		})
	})

	for _, env := range p.Environments {
		if env.Env == "test" && env.Pending == 0 && env.Conflicts == 0 && env.Blockers == 0 && env.Deleted == 0 {
			continue
		}
		title := releaseEnvironment(env.Env)
		if env.Env == "test" {
			title += " · 来源草稿"
		} else if len(env.Projects) == 0 && len(p.Projects) > 1 {
			title += " · 多应用汇总"
		} else {
			title += " · 变更预览"
		}
		releaseCard(c, pal, "env-"+env.Env, title, func() {
			a.releaseChangeTags(c, env.ChangeCounts)
			for _, project := range env.Projects {
				ui.Column(c.Key(project.Code)).Gap(6).FillWidth().Padding(8, 0, 0, 0).
					BorderWidth(1, 0, 0, 0).BorderColor(pal.border).Children(func() {
					name := project.Code
					if label := releaseProjectName(project.Code, r.apps); label != "" {
						name = label + " · " + name
					}
					ui.Text(c.Key("name"), name).FontSize(12).FontWeight(600).TextColor(pal.text)
					a.releaseChangeTags(c, project.ChangeCounts)
				})
			}
			if len(env.Skipped) > 0 {
				ui.Text(c.Key("skipped"), "跳过语种 · "+strings.Join(env.Skipped, "、")).FontSize(12).TextColor(pal.muted)
			}
		})
	}
	if p.Note != "" {
		ui.Text(c.Key("note"), "发布说明 · "+p.Note).FontSize(12).TextColor(pal.muted).Selectable()
	}
	warning := "确认后会发布来源及目标环境中所选应用的全部草稿，包括删除项。"
	for _, e := range p.Environments {
		if e.Conflicts > 0 {
			warning += " 覆盖冲突将另行确认。"
			break
		}
	}
	ui.Row(c.Key("release-warning")).Gap(8).Padding(10, 12).FillWidth().Radius(8).Background(pal.dangerFg.Alpha(.08)).Children(func() {
		ui.Icon(c.Key("notice"), iconInfo).FontSize(14).TextColor(pal.dangerFg).Shrink(0)
		ui.Text(c.Key("warning"), warning).FontSize(12).TextColor(pal.text).Grow(1).MinWidth(0)
	})
}

func (a *app) releaseChangeTags(c *ui.Context, counts rc.ChangeCounts) {
	p := a.pal
	ui.Row(c.Key("counts")).Gap(6).Wrap().Children(func() {
		releaseTag(c, "added", fmt.Sprintf("新增 %d", counts.Added), p.accent)
		releaseTag(c, "modified", fmt.Sprintf("修改 %d", counts.Modified), p.text)
		for _, item := range []struct {
			label string
			n     int
			color ui.Color
		}{
			{"已有草稿", counts.Pending, p.muted}, {"删除", counts.Deleted, p.dangerFg},
			{"冲突", counts.Conflicts, p.dangerFg}, {"阻断", counts.Blockers, p.dangerFg},
		} {
			if item.n > 0 {
				releaseTag(c, item.label, fmt.Sprintf("%s %d", item.label, item.n), item.color)
			}
		}
	})
}

func (a *app) releaseConfirmation(c *ui.Context, r *releaseCenter) {
	p := a.pal
	preview := syncPrompt(r.prompt)
	build := parseReleaseBuildReview(r.prompt)
	label := "确认执行"
	switch r.prompt.Event {
	case "credentialRequired":
		label = "继续"
	case "conflict":
		label = "确认覆盖冲突"
	default:
		if preview != nil {
			label = "确认同步并发布"
		} else if build != nil {
			label = "确认提交构建"
			if build.env == "prod" {
				label = "确认提交生产构建"
			}
		}
	}
	ui.Scroll(c.Key("release-review-" + r.prompt.PromptID)).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c.Key("review-body")).FillWidth().Padding(18, 22).Gap(12).Children(func() {
			a.releaseStatuses(c, r)
			if preview != nil {
				a.releaseSyncPreview(c, r, preview)
				return
			}
			if build != nil {
				a.releaseBuildReviewView(c, r, build)
				return
			}
			releaseCard(c, p, "confirm", "请核对本次操作", func() {
				ui.Text(c.Key("message"), r.prompt.Text).Selectable().FontSize(13)
				if r.prompt.Event == "credentialRequired" {
					releaseInput(c, "credential", "安全输入", &r.input, true)
				}
			})
		})
	})
	ui.Row(c.Key("review-footer")).FillWidth().Shrink(0).Gap(8).Wrap().Justify(ui.End).AlignItems(ui.Center).
		Padding(10, 22).BorderWidth(1, 0, 0, 0).BorderColor(p.border).Children(func() {
		if ui.Button(c.Key("cancel"), locales.ButtonCancel()).Clicked() {
			r.respond(false)
			return
		}
		approve := ui.PrimaryButton(c.Key("approve"), label)
		if r.prompt.Event == "conflict" {
			approve.Background(p.dangerFill).TextColor(p.dangerText)
		}
		if approve.Clicked() {
			r.respond(true)
			r.progress = "正在处理，请勿重复提交…"
		}
	})
}
