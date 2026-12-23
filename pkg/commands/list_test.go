package commands

import (
	"slices"
	"testing"
)

// TestGetInstalledVersionsSortsBySemver 校验已安装版本按版本号倒序，而不是字符串序。
// 字符串比较会认为 "1.9.0" 大于 "1.10.0"，把更老的版本排到最前面。
func TestGetInstalledVersionsSortsBySemver(t *testing.T) {
	root := newTestGvmRoot(t)

	// 故意打乱顺序创建，避免目录创建顺序掩盖排序问题。
	for _, version := range []string{"1.10.0", "1.9.0", "1.25.1", "1.24.13"} {
		seedInstalledVersion(t, root, version)
	}

	got := GetInstalledVersions()
	want := []string{"1.25.1", "1.24.13", "1.10.0", "1.9.0"}

	if !slices.Equal(got, want) {
		t.Errorf("GetInstalledVersions() = %v, want %v", got, want)
	}
}

// TestGetInstalledVersionsTreatsUnparsableNamesAsLast 校验目录名不是合法版本号时
// 不会让排序崩掉或报错，只是按字符串序排在可解析版本之后。
func TestGetInstalledVersionsTreatsUnparsableNamesAsLast(t *testing.T) {
	root := newTestGvmRoot(t)

	for _, version := range []string{"backup", "1.25.1", "1.24.0"} {
		seedInstalledVersion(t, root, version)
	}

	got := GetInstalledVersions()
	want := []string{"1.25.1", "1.24.0", "backup"}

	if !slices.Equal(got, want) {
		t.Errorf("GetInstalledVersions() = %v, want %v", got, want)
	}
}
