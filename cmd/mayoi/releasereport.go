package main

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
)

const releaseReportsDir = ".local/state/i18n-env-sync/reports"

var releaseReportName = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}-\d{2}-\d{2}\.\d{3}Z-\d+\.json$`)

func openReleaseReport(path string) (*os.Root, string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, "", err
	}
	name := filepath.Base(path)
	if !filepath.IsAbs(path) || filepath.Dir(filepath.Clean(path)) != filepath.Join(home, releaseReportsDir) || !releaseReportName.MatchString(name) {
		return nil, "", errors.New("not a generated language report")
	}
	user, err := os.OpenRoot(home)
	if err != nil {
		return nil, "", err
	}
	defer user.Close()
	reports, err := user.OpenRoot(releaseReportsDir)
	if err != nil {
		return nil, "", err
	}
	info, err := reports.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		reports.Close()
		return nil, "", errors.New("not a regular generated language report")
	}
	return reports, name, nil
}

func (r *releaseCenter) canDeleteReport(row releaseRecord) bool {
	if row.Path == "" || (row.Action != "sync" && row.Action != "verify") {
		return false
	}
	for _, other := range r.history {
		if other.key() != row.key() && filepath.Clean(other.Path) == filepath.Clean(row.Path) {
			return false
		}
	}
	report, _, err := openReleaseReport(row.Path)
	if err != nil {
		return false
	}
	report.Close()
	return true
}
