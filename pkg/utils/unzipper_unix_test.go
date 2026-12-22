//go:build linux || darwin

package utils

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// TestUntarFileClosesEachFileAfterWriting 校验解压时每个文件写完就关，而不是把 Close
// 全部攒到函数返回才执行。Go SDK 有一万五千多个文件，在 ulimit -n 为 1024 的 Linux
// 和 256 的 macOS 上，攒着不关会直接耗尽 fd，解压中途失败并留下不完整的版本目录。
func TestUntarFileClosesEachFileAfterWriting(t *testing.T) {
	const fileCount = 500

	archive := filepath.Join(t.TempDir(), "many.tar.gz")
	writeTarGz(t, archive, fileCount)

	// 把软限制压到远小于 fileCount，让"忘记及时 Close"必然暴露。
	limitFileDescriptors(t, 128)

	dest := t.TempDir()
	if err := Unzip(archive, dest); err != nil {
		t.Fatalf("extracting %d files failed: %v", fileCount, err)
	}

	for i := 0; i < fileCount; i++ {
		want := fmt.Sprintf("go/pkg/f%04d.txt", i)
		got, err := os.ReadFile(filepath.Join(dest, want))
		if err != nil {
			t.Fatalf("expected %s to be extracted: %v", want, err)
		}
		if string(got) != "hello" {
			t.Fatalf("%s content = %q, want %q", want, got, "hello")
		}
	}
}

// writeTarGz 生成一个含 fileCount 个小文件的 tar.gz 归档。
func writeTarGz(t *testing.T, path string, fileCount int) {
	t.Helper()

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)

	body := []byte("hello")
	for i := 0; i < fileCount; i++ {
		header := &tar.Header{
			Name:     fmt.Sprintf("go/pkg/f%04d.txt", i),
			Mode:     0644,
			Size:     int64(len(body)),
			Typeflag: tar.TypeReg,
		}
		if err := tw.WriteHeader(header); err != nil {
			t.Fatalf("write tar header failed: %v", err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatalf("write tar body failed: %v", err)
		}
	}

	if err := tw.Close(); err != nil {
		t.Fatalf("close tar writer failed: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("close gzip writer failed: %v", err)
	}

	if err := os.WriteFile(path, buf.Bytes(), 0644); err != nil {
		t.Fatalf("write archive failed: %v", err)
	}
}

// limitFileDescriptors 把本进程的 RLIMIT_NOFILE 软限制压到 limit，测试结束后还原。
func limitFileDescriptors(t *testing.T, limit uint64) {
	t.Helper()

	var rlimit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &rlimit); err != nil {
		t.Skipf("cannot read RLIMIT_NOFILE: %v", err)
	}

	original := rlimit.Cur
	t.Cleanup(func() {
		rlimit.Cur = original
		if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &rlimit); err != nil {
			t.Errorf("restore RLIMIT_NOFILE failed: %v", err)
		}
	})

	if limit > rlimit.Max {
		limit = rlimit.Max
	}
	rlimit.Cur = limit
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &rlimit); err != nil {
		t.Skipf("cannot lower RLIMIT_NOFILE: %v", err)
	}
}
