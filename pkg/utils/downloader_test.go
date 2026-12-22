package utils

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestDownloadFileLeavesNoPartialFileWhenConnectionBreaks 校验下载中途断开时
// 不会在 destPath 留下残缺文件。install.go 用 os.Stat(destPath) 判断"已下载"，
// 一旦留下残缺文件，后续 install 会跳过下载直接去解压它，用户将永久卡住。
func TestDownloadFileLeavesNoPartialFileWhenConnectionBreaks(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 声明 4KB 却只写一小段就断开连接，模拟网络中断。
		w.Header().Set("Content-Length", "4096")
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, "partial content")
		w.(http.Flusher).Flush()
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			conn.Close()
		}
	}))
	defer server.Close()

	dir := t.TempDir()
	dest := filepath.Join(dir, "go1.25.1.linux-amd64.tar.gz")

	err := downloadFile(server.URL, dest, io.Discard)
	if err == nil {
		t.Fatal("expected an error from a broken download, got nil")
	}

	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Errorf("expected no file at %s after a failed download, stat error = %v", dest, statErr)
	}

	leftovers, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read download directory failed: %v", err)
	}
	if len(leftovers) != 0 {
		t.Errorf("expected the download directory to stay empty, found %d leftover entries", len(leftovers))
		for _, entry := range leftovers {
			t.Errorf("  leftover: %s", entry.Name())
		}
	}
}

// TestDownloadFileWritesWholeFileOnSuccess 校验改用临时文件后，正常下载依然把
// 完整内容落到 destPath，且不残留 .part 文件。
func TestDownloadFileWritesWholeFileOnSuccess(t *testing.T) {
	body := "the whole go distribution, honest"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, body)
	}))
	defer server.Close()

	dir := t.TempDir()
	dest := filepath.Join(dir, "go1.25.1.linux-amd64.tar.gz")

	if err := downloadFile(server.URL, dest, io.Discard); err != nil {
		t.Fatalf("DownloadFile failed: %v", err)
	}

	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("read downloaded file failed: %v", err)
	}
	if string(got) != body {
		t.Errorf("downloaded content = %q, want %q", got, body)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read download directory failed: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "go1.25.1.linux-amd64.tar.gz" {
		t.Errorf("expected only the final archive in %s, found %v", dir, entryNames(entries))
	}
}

func entryNames(entries []os.DirEntry) []string {
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// TestDownloadFileAllowsSlowButProgressingDownload 校验超时只约束建连和等待响应头，
// 不约束 body 传输本身。Go 发行包约 80MB，慢链路要几分钟才下得完，若把整个请求
// 卡死在超时值上，下载必然中断——而且会顺带留下残缺文件。
func TestDownloadFileAllowsSlowButProgressingDownload(t *testing.T) {
	const (
		chunks   = 8
		interval = 60 * time.Millisecond
	)
	transferDuration := time.Duration(chunks) * interval

	originalTimeout := httpTimeout
	httpTimeout = 100 * time.Millisecond
	t.Cleanup(func() { httpTimeout = originalTimeout })

	if httpTimeout >= transferDuration {
		t.Fatalf("test needs httpTimeout (%v) shorter than the transfer duration (%v)", httpTimeout, transferDuration)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		for i := 0; i < chunks; i++ {
			io.WriteString(w, "x")
			w.(http.Flusher).Flush()
			time.Sleep(interval)
		}
	}))
	defer server.Close()

	dir := t.TempDir()
	dest := filepath.Join(dir, "slow.tar.gz")

	if err := downloadFile(server.URL, dest, io.Discard); err != nil {
		t.Fatalf("a slow but progressing download must not be cut off, got: %v", err)
	}

	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("read downloaded file failed: %v", err)
	}
	if len(got) != chunks {
		t.Errorf("downloaded %d bytes, want %d", len(got), chunks)
	}
}

// TestDownloadFileAbortsWhenConnectionStalls 校验连接彻底卡死时下载会自行中断。
// 不再对整个请求设总时长上限后，慢速下载不会被误杀，但真正的死连接必须由
// 空闲看门狗兜底，否则 gvm install 会永远挂在那里。
func TestDownloadFileAbortsWhenConnectionStalls(t *testing.T) {
	originalStall := stallTimeout
	stallTimeout = 100 * time.Millisecond
	t.Cleanup(func() { stallTimeout = originalStall })

	// handler 发一个字节后彻底停住，之后再也不发数据。
	handlerDone := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, "x")
		w.(http.Flusher).Flush()
		<-handlerDone
	}))
	// 必须先放开 handler 再关 server，否则 Close() 会一直等这个挂住的请求。
	t.Cleanup(func() {
		close(handlerDone)
		server.CloseClientConnections()
		server.Close()
	})

	dir := t.TempDir()
	dest := filepath.Join(dir, "stalled.tar.gz")

	errCh := make(chan error, 1)
	go func() { errCh <- downloadFile(server.URL, dest, io.Discard) }()

	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("expected an error from a stalled download, got nil")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("a stalled download was not aborted within 3s")
	}

	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Errorf("expected no file at %s after an aborted download, stat error = %v", dest, statErr)
	}
}
