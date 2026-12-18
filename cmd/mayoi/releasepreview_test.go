package main

import (
	"encoding/json"
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	rc "mayoi/internal/releasecenter"
)

const legacySyncPrompt = `test → pre,prod
portal-apaas-microapp, portal-apaas-console-bff
同步发布说明
保留第二行
test   新增 0 · 修改 0 · 草稿 0 · 冲突 0 · 阻断 0 · 已发布 0 · 已校验 0 · 跳过 无
pre   新增 4703 · 修改 3 · 草稿 0 · 冲突 0 · 阻断 0 · 已发布 0 · 已校验 0 · 跳过 vi-VN
prod   新增 25 · 修改 1 · 草稿 3 · 冲突 1 · 阻断 0 · 已发布 0 · 已校验 0 · 跳过 vi-VN, ja-JP
将发布来源和目标的全部所选草稿，含删除。另需确认冲突。`

func TestReleaseSyncPreviewCompatibility(t *testing.T) {
	p := syncPrompt(rc.Event{Event: "confirmationRequired", Text: legacySyncPrompt})
	if p == nil || len(p.Projects) != 2 || len(p.Environments) != 3 || p.Note != "同步发布说明\n保留第二行" {
		t.Fatalf("legacy prompt not interpreted: %+v", p)
	}
	if e := p.Environments[1]; e.Added != 4703 || len(e.Projects) != 0 || len(e.Skipped) != 1 {
		t.Fatalf("legacy totals must not be assigned to a single project: %+v", e)
	}
	if e := p.Environments[2]; e.Conflicts != 1 || e.Pending != 3 || len(e.Skipped) != 2 {
		t.Fatal(e)
	}
	if syncPrompt(rc.Event{Event: "conflict", Text: legacySyncPrompt}) != nil ||
		syncPrompt(rc.Event{Event: "confirmationRequired", Text: "预发布构建"}) != nil {
		t.Fatal("non-sync prompt must continue to use its original text")
	}
}

func TestReleaseSyncPreviewByProject(t *testing.T) {
	var e rc.Event
	err := json.Unmarshal([]byte(`{"event":"confirmationRequired","preview":{"kind":"language-sync","note":"常规更新","projects":["portal-apaas-microapp","portal-apaas-console-bff"],"environments":[{"env":"test"},{"env":"pre","added":4703,"modified":3,"skipped":["vi-VN"],"projects":[{"code":"portal-apaas-microapp","added":4376,"modified":3},{"code":"portal-apaas-console-bff","added":327}]}]}}`), &e)
	if err != nil {
		t.Fatal(err)
	}
	p := syncPrompt(e)
	if p == nil || p.Environments[1].Projects[0].Added != 4376 || p.Environments[1].Projects[1].Added != 327 {
		t.Fatalf("structured counts not preserved: %+v", p)
	}
	locale := i18n.Locale()
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return locale }) })
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	hs := newHarness(t, false)
	r := &releaseCenter{prompt: e, answer: make(chan rc.Answer, 1)}
	answer := r.answer
	hs.a.releaseOpen = true
	hs.tt = ui.NewTester(func(c *ui.Context) {
		hs.a.pal = hs.a.applyTheme(c)
		if r.answer != nil {
			hs.a.releaseDialog(c, r)
		}
	}, 1200, 760)
	hs.settle()
	for _, text := range []string{"语言库同步预览", "同步范围 · 2 个应用", "门户主应用", "控制台", "新增 4376", "新增 327", "跳过语种 · vi-VN", "确认同步并发布"} {
		if !hs.tt.HasText(text) {
			t.Fatalf("missing %q: %v", text, hs.tt.Texts())
		}
	}
	hs.shot("release-sync-preview")
	hs.tt.SetSize(480, 400)
	hs.settle()
	if err := hs.tt.Click("取消"); err != nil {
		t.Fatal("cancel must remain clickable in a short window:", err)
	}
	select {
	case result := <-answer:
		if result.Approved {
			t.Fatal("cancel must not publish")
		}
	default:
		t.Fatal("cancel sent no answer")
	}
}
