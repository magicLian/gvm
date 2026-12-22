package utils

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

// TestUnzipFileExtractsNestedEntries 校验 zip 归档的解压结果：显式目录项、
// 隐式父目录和文件内容都要正确落地。
func TestUnzipFileExtractsNestedEntries(t *testing.T) {
	files := map[string]string{
		"go/VERSION":    "go1.25.1",
		"go/bin/go":     "binary",
		"go/pkg/tool/x": "tool",
	}

	archive := filepath.Join(t.TempDir(), "go.zip")
	writeZip(t, archive, files)

	dest := t.TempDir()
	if err := Unzip(archive, dest); err != nil {
		t.Fatalf("Unzip failed: %v", err)
	}

	for name, want := range files {
		got, err := os.ReadFile(filepath.Join(dest, name))
		if err != nil {
			t.Fatalf("expected %s to be extracted: %v", name, err)
		}
		if string(got) != want {
			t.Errorf("%s content = %q, want %q", name, got, want)
		}
	}
}

// writeZip 生成一个 zip 归档，包含 files 以及它们父目录的显式目录项。
func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()

	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create zip failed: %v", err)
	}
	defer file.Close()

	zw := zip.NewWriter(file)

	// 显式写入父目录项，覆盖归档里带目录项的情况。
	// zip 靠名字末尾的 "/" 判定目录项，所以这里不需要额外标志位。
	dirs := []string{"go/", "go/bin/", "go/pkg/", "go/pkg/tool/"}
	for _, dir := range dirs {
		// 目录项不带内容，写入后立即关闭该 entry。
		if _, err := zw.CreateHeader(&zip.FileHeader{Name: dir, Method: zip.Deflate}); err != nil {
			t.Fatalf("write zip dir entry %s failed: %v", dir, err)
		}
	}

	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %s failed: %v", name, err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("write zip entry %s failed: %v", name, err)
		}
	}

	if err := zw.Close(); err != nil {
		t.Fatalf("close zip writer failed: %v", err)
	}
}
