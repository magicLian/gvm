package commands

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// skipOnWindows 跳过 Windows：那边归档是 zip，而这里的辅助函数只构造 tar.gz。
func skipOnWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("windows uses zip archives; these tests only build tar.gz")
	}
}

// TestInstallKeepsCurrentVersionWhenOneIsAlreadySelected 校验 install 预装新版本时
// 不会改动当前正在使用的版本。切换版本是 gvm use 的职责，预装几个版本就把当前
// 版本换掉会让人措手不及。
func TestInstallKeepsCurrentVersionWhenOneIsAlreadySelected(t *testing.T) {
	skipOnWindows(t)

	root := newTestGvmRoot(t)

	// 用户已经在用 1.24.0。
	seededGoDir := seedInstalledVersion(t, root, "1.24.0")
	if err := os.Symlink(seededGoDir, filepath.Join(root, "current")); err != nil {
		t.Fatalf("seed current link failed: %v", err)
	}

	// 再预装一个 1.25.1。
	seedArchive(t, root, "1.25.1")
	Install("1.25.1")

	if got := currentTarget(t, root); got != seededGoDir {
		t.Errorf("install changed the current version: current -> %s, want %s", got, seededGoDir)
	}

	// 新版本本身要装好。
	newBinary := filepath.Join(root, "versions", "1.25.1", "go", "bin", "go")
	if _, err := os.Stat(newBinary); err != nil {
		t.Errorf("expected 1.25.1 to be installed: %v", err)
	}
}

// TestInstallSelectsVersionWhenNoneIsSelected 校验第一次安装时 current 会被指向新版本，
// 否则用户装完第一个版本后 PATH 里依然没有 go。
func TestInstallSelectsVersionWhenNoneIsSelected(t *testing.T) {
	skipOnWindows(t)

	root := newTestGvmRoot(t)
	seedArchive(t, root, "1.25.1")

	Install("1.25.1")

	want := filepath.Join(root, "versions", "1.25.1", "go")
	if got := currentTarget(t, root); got != want {
		t.Errorf("current -> %s, want %s", got, want)
	}
}

// TestInstallRepairsBrokenCurrentLink 校验 current 指向失效目标时 install 会接管它。
// 指向已删除版本的 current 等于没有当前版本，必须重新指向新装的版本，
// 否则用户的 PATH 会一直断着，而且 install 还会报 EEXIST 失败。
func TestInstallRepairsBrokenCurrentLink(t *testing.T) {
	skipOnWindows(t)

	root := newTestGvmRoot(t)

	// current 指向一个已被删除的版本。
	stale := filepath.Join(root, "versions", "1.24.0", "go")
	if err := os.Symlink(stale, filepath.Join(root, "current")); err != nil {
		t.Fatalf("seed broken current link failed: %v", err)
	}

	seedArchive(t, root, "1.25.1")
	Install("1.25.1")

	want := filepath.Join(root, "versions", "1.25.1", "go")
	if got := currentTarget(t, root); got != want {
		t.Errorf("current -> %s, want %s", got, want)
	}
}

// newTestGvmRoot 把 GVM_ROOT 指到一个临时目录，绝不碰用户真实的安装。
func newTestGvmRoot(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	t.Setenv("GVM_ROOT", root)
	return root
}

// seedInstalledVersion 在 GVM_ROOT 下伪造一个已安装好的版本目录，返回其 go 目录。
func seedInstalledVersion(t *testing.T, root, version string) string {
	t.Helper()

	goDir := filepath.Join(root, "versions", version, "go")
	if err := os.MkdirAll(filepath.Join(goDir, "bin"), 0755); err != nil {
		t.Fatalf("create %s failed: %v", goDir, err)
	}
	return goDir
}

// seedArchive 把伪造的 SDK 归档放进 archives/，让 Install 跳过下载。
func seedArchive(t *testing.T, root, version string) {
	t.Helper()

	archive := filepath.Join(root, "archives", buildDownloadFileName(version, runtime.GOOS, runtime.GOARCH))
	if err := os.MkdirAll(filepath.Dir(archive), 0755); err != nil {
		t.Fatalf("create archives directory failed: %v", err)
	}
	if err := os.WriteFile(archive, buildFakeSDKArchive(t, version), 0644); err != nil {
		t.Fatalf("write %s failed: %v", archive, err)
	}
}

// buildFakeSDKArchive 生成一个含 VERSION 和 bin/go 的最小 tar.gz。
func buildFakeSDKArchive(t *testing.T, version string) []byte {
	t.Helper()

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)

	files := map[string]string{
		"go/VERSION": "go" + version,
		"go/bin/go":  "#!/bin/sh\necho go" + version + "\n",
	}
	for name, body := range files {
		header := &tar.Header{
			Name:     name,
			Mode:     0755,
			Size:     int64(len(body)),
			Typeflag: tar.TypeReg,
		}
		if err := tw.WriteHeader(header); err != nil {
			t.Fatalf("write tar header %s failed: %v", name, err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatalf("write tar body %s failed: %v", name, err)
		}
	}

	if err := tw.Close(); err != nil {
		t.Fatalf("close tar writer failed: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("close gzip writer failed: %v", err)
	}

	return buf.Bytes()
}

// currentTarget 读出 current 符号链接指向的目标。
func currentTarget(t *testing.T, root string) string {
	t.Helper()

	target, err := os.Readlink(filepath.Join(root, "current"))
	if err != nil {
		t.Fatalf("read current link failed: %v", err)
	}
	return target
}
