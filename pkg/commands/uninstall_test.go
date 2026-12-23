package commands

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestUninstallRemovesCachedArchive 校验卸载会连带删掉 archives/ 里的归档。
// 归档只是下载缓存，不删的话每个版本会永久占着 70-80MB。
func TestUninstallRemovesCachedArchive(t *testing.T) {
	root := newTestGvmRoot(t)

	// 装两个版本，两个都有归档缓存。
	for _, version := range []string{"1.24.0", "1.25.1"} {
		seedInstalledVersion(t, root, version)
		seedArchive(t, root, version)
	}

	Uninstall("1.24.0")

	// 版本目录要没了。
	versionDir := filepath.Join(root, "versions", "1.24.0")
	if _, err := os.Stat(versionDir); !os.IsNotExist(err) {
		t.Errorf("expected %s to be removed, stat error = %v", versionDir, err)
	}

	// 归档也要没了。
	archive := archivePath(root, "1.24.0")
	if _, err := os.Stat(archive); !os.IsNotExist(err) {
		t.Errorf("expected the cached archive to be removed, stat error = %v", err)
	}

	// 另一个版本和它的归档都必须原封不动。
	if _, err := os.Stat(filepath.Join(root, "versions", "1.25.1", "go")); err != nil {
		t.Errorf("expected 1.25.1 to stay installed: %v", err)
	}
	if _, err := os.Stat(archivePath(root, "1.25.1")); err != nil {
		t.Errorf("expected the 1.25.1 archive to stay cached: %v", err)
	}
}

// TestUninstallKeepsArchiveWhenVersionIsCurrent 校验当前版本受保护时，归档也不会被误删。
// 版本没删掉却把缓存删了，会让用户白下一遍 70MB。
func TestUninstallKeepsArchiveWhenVersionIsCurrent(t *testing.T) {
	skipOnWindows(t)

	root := newTestGvmRoot(t)

	seedInstalledVersion(t, root, "1.25.1")
	seedArchive(t, root, "1.25.1")
	if err := os.Symlink(filepath.Join(root, "versions", "1.25.1", "go"), filepath.Join(root, "current")); err != nil {
		t.Fatalf("seed current link failed: %v", err)
	}

	Uninstall("1.25.1")

	if _, err := os.Stat(filepath.Join(root, "versions", "1.25.1", "go")); err != nil {
		t.Errorf("the current version must not be removed: %v", err)
	}
	if _, err := os.Stat(archivePath(root, "1.25.1")); err != nil {
		t.Errorf("the current version's archive must not be removed: %v", err)
	}
}

// archivePath 返回某个版本在当前平台下的归档缓存路径。
func archivePath(root, version string) string {
	return filepath.Join(root, "archives", buildDownloadFileName(version, runtime.GOOS, runtime.GOARCH))
}
