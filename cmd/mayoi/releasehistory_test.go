package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	rc "mayoi/internal/releasecenter"
	"mayoi/locales"
)

func TestReleaseHistoryDeletePersistsAndLeavesReports(t *testing.T) {
	root := t.TempDir()
	report := filepath.Join(root, "sample-report.json")
	if err := os.WriteFile(report, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	r := &releaseCenter{root: root, m: &mayoi{}, batch: 4}
	finished := releaseRecord{Batch: 1, Env: "pre", Action: "verify", Path: report, Task: rc.Task{Status: "SUCCESS"}}
	r.record(finished)
	r.record(releaseRecord{Batch: 2, Env: "pre", Action: "build", Task: rc.Task{Queue: "7", Status: "RUNNING"}})
	r.record(releaseRecord{Batch: 3, Env: "prod", Action: "build", Task: rc.Task{Status: "UNKNOWN"}})
	r.record(releaseRecord{Batch: 4, Env: "pre", Action: "verify", Task: rc.Task{Status: "FAILURE"}})
	for _, active := range r.history[:3] {
		if r.deleteRecordWithReport(active.key(), false) {
			t.Fatalf("must not remove unconfirmed or active record: %+v", active)
		}
	}
	if !r.deleteRecordWithReport(finished.key(), false) {
		t.Fatal("finished record not deleted")
	}
	raw, err := os.ReadFile(filepath.Join(root, "history.json"))
	if err != nil {
		t.Fatal(err)
	}
	var saved []releaseRecord
	if err := json.Unmarshal(raw, &saved); err != nil || len(saved) != 3 || saved[2].Batch != 2 {
		t.Fatalf("wrong persisted records: %s (%v)", raw, err)
	}
	if _, err := os.Stat(report); err != nil {
		t.Fatalf("report must stay in place: %v", err)
	}
}

func TestReleaseHistoryDeleteFailureKeepsRecord(t *testing.T) {
	r := &releaseCenter{root: filepath.Join(t.TempDir(), "unavailable")}
	row := releaseRecord{Batch: 1, Task: rc.Task{Status: "SUCCESS"}}
	r.history = []releaseRecord{row}
	if r.deleteRecordWithReport(row.key(), false) || len(r.history) != 1 || r.historyError == "" {
		t.Fatal("failed save must not hide the record")
	}
}

func TestReleaseHistoryLayoutAndDeleteConfirmation(t *testing.T) {
	hs := newHarness(t, false)
	r := &releaseCenter{root: t.TempDir(), m: &mayoi{}}
	r.form.page = 3
	r.record(releaseRecord{Batch: 1, Env: "pre", Action: "verify", Path: "/example/language-report.json", Task: rc.Task{Status: "FAILURE", Project: "语言库", Message: historyDetailFixture}})
	r.record(releaseRecord{Batch: 2, Env: "prod", Action: "build", Task: rc.Task{Status: "RUNNING", Queue: "3", Project: "portal-apaas-microapp"}})
	hs.a.releaseOpen = true
	hs.tt = ui.NewTester(func(c *ui.Context) {
		hs.a.pal = hs.a.applyTheme(c)
		if hs.a.releaseOpen {
			hs.a.releaseDialog(c, r)
		}
		hs.a.confirmView(c)
	}, 1100, 690)
	hs.settle()
	for _, label := range []string{"操作 / 项目", "时间", "环境", "状态", "语言库校验", "预发布 Pre", "执行中"} {
		if !hs.tt.HasText(label) {
			t.Fatalf("missing %q: %v", label, hs.tt.Texts())
		}
	}
	if hs.tt.HasText("校验差异的示例") {
		t.Fatal("details should start collapsed")
	}
	hs.shot("release-history")
	if err := hs.tt.Click("查看记录详情"); err != nil {
		t.Fatal(err)
	}
	hs.settle()
	if !hs.tt.HasText("校验差异的示例") || !hs.tt.HasText("已校验") || !hs.tt.HasText("vi-VN") {
		t.Fatal("details did not expand into aligned columns:", hs.tt.Texts())
	}
	if hs.tt.HasText("新增 0 · 修改 0") {
		t.Fatal("details continued to show the raw bridge summary")
	}
	hs.shot("release-history-expanded")
	if err := hs.tt.Click("删除记录"); err != nil {
		t.Fatal(err)
	}
	hs.settle()
	if !hs.tt.HasText("删除这条操作记录？") {
		t.Fatal("confirmation missing")
	}
	if err := hs.tt.Click(locales.ButtonCancel()); err != nil {
		t.Fatal(err)
	}
	hs.settle()
	if len(r.history) != 2 {
		t.Fatal("cancelling must not remove the record")
	}
	hs.tt.SetSize(510, 440)
	hs.settle()
	if err := hs.tt.Click("删除记录"); err != nil {
		t.Fatal(err)
	}
	hs.settle()
	if err := hs.tt.Click(locales.ButtonDelete()); err != nil {
		t.Fatal(err)
	}
	hs.settle()
	if len(r.history) != 1 || r.history[0].Batch != 2 {
		t.Fatal("wrong record removed")
	}
}

func TestReleaseHistoryPhysicalReportDeletion(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, releaseReportsDir)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	report := filepath.Join(dir, "2026-12-18T08-52-46.985Z-123.json")
	if err := os.WriteFile(report, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	r := &releaseCenter{root: t.TempDir()}
	row := releaseRecord{Batch: 1, Action: "verify", Path: report, Task: rc.Task{Status: "FAILURE"}}
	r.record(row)
	shared := row
	shared.Batch = 2
	r.record(shared)
	if r.deleteRecordWithReport(row.key(), true) || !r.deleteRecordWithReport(shared.key(), false) {
		t.Fatal("shared report not protected")
	}
	if _, err := os.Stat(report); err != nil {
		t.Fatal("shared report shouldn't have been removed:", err)
	}
	if !r.deleteRecordWithReport(row.key(), true) || len(r.history) != 0 {
		t.Fatal("record and report not deleted")
	}
	if _, err := os.Stat(report); !os.IsNotExist(err) {
		t.Fatal("report was not physically deleted:", err)
	}

	outside := filepath.Join(home, "keep.json")
	if err := os.WriteFile(outside, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, report); err != nil {
		t.Fatal(err)
	}
	r.record(row)
	if r.deleteRecordWithReport(row.key(), true) {
		t.Fatal("symbolic link was treated as a generated report")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatal("outside file was touched:", err)
	}
}

const historyDetailFixture = `pre 预检
test   新增 0 · 修改 0 · 草稿 0 · 冲突 0 · 阻断 0 · 已发布 0 · 已校验 2 · 跳过 无
pre   新增 0 · 修改 0 · 草稿 0 · 冲突 0 · 阻断 0 · 已发布 0 · 已校验 0 · 跳过 vi-VN
校验差异的示例`

func TestReleaseHistorySummaryPreservesCountsAndUnrecognisedText(t *testing.T) {
	rows, extra := splitReleaseHistorySummary(historyDetailFixture)
	if len(rows) != 2 || rows[0].environment != "test" || rows[0].metrics[6] != "2" ||
		rows[1].environment != "pre" || rows[1].skipped != "vi-VN" || extra != "pre 预检\n校验差异的示例" {
		t.Fatalf("unexpected history summary: %+v, %q", rows, extra)
	}
	unknown := "pre 新格式 · 保留原样"
	if rows, extra := splitReleaseHistorySummary(unknown); len(rows) != 0 || extra != unknown {
		t.Fatalf("unexpected format should remain as text: %+v, %q", rows, extra)
	}
}
