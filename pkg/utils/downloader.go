package utils

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/schollz/progressbar/v3"
)

// httpTimeout bounds connection establishment, the TLS handshake and waiting for
// the response headers. It deliberately does not bound the transfer of the body
// itself: a Go distribution is ~80MB, so capping the whole request would cut off
// any link too slow to finish within the limit and leave a truncated archive.
var httpTimeout = 30 * time.Second

// stallTimeout is how long a download may go without receiving a single byte
// before it is abandoned. Now that the request has no overall deadline, a
// genuinely dead connection would otherwise hang gvm forever.
var stallTimeout = 60 * time.Second

// DownloadFile Download file from url to destPath with progress bar
func DownloadFile(fileUrl, destPath string) error {
	return downloadFile(fileUrl, destPath, os.Stdout)
}

// downloadFile Download file from url to destPath, reporting progress to progress.
func downloadFile(fileUrl, destPath string, progress io.Writer) error {
	// Ensure the directory exists
	if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
		return fmt.Errorf("create directory failed: %v", err)
	}

	client := &http.Client{
		Transport: &http.Transport{
			DialContext:           (&net.Dialer{Timeout: httpTimeout}).DialContext,
			TLSHandshakeTimeout:   httpTimeout,
			ResponseHeaderTimeout: httpTimeout,
		},
	}
	// The watchdog cancels this context once the transfer stops making progress.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, fileUrl, nil)
	if err != nil {
		return fmt.Errorf("build request failed: %v", err)
	}

	resp, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("send HTTP request failed: %v", err)
	}
	defer resp.Body.Close()

	// Check status code
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed: status code %d", resp.StatusCode)
	}

	// Create progress bar
	bar := progressbar.NewOptions64(
		resp.ContentLength,
		progressbar.OptionSetDescription("Downloading..."),
		progressbar.OptionSetWriter(progress),
		progressbar.OptionSetWidth(30),
		progressbar.OptionShowBytes(true),
		progressbar.OptionSetTheme(progressbar.Theme{
			Saucer:        "=",
			SaucerHead:    ">",
			SaucerPadding: " ",
			BarStart:      "[",
			BarEnd:        "]",
		}),
	)

	// Download into a temporary file first. A broken connection must never leave
	// a truncated file at destPath: Install treats an existing archive as
	// "already downloaded" and skips re-downloading it, so a leftover partial
	// file would make every later install fail at the unzip step.
	out, err := os.CreateTemp(filepath.Dir(destPath), "."+filepath.Base(destPath)+".*.part")
	if err != nil {
		return fmt.Errorf("create temporary file failed: %v", err)
	}
	tempPath := out.Name()

	// Both become no-ops once the file has been renamed into place.
	defer out.Close()
	defer os.Remove(tempPath)

	// 空闲看门狗：每收到字节就顺延期限，超过 stallTimeout 毫无进展就取消请求。
	watchdog := time.AfterFunc(stallTimeout, cancel)
	defer watchdog.Stop()

	// Write response content to file + update progress bar
	_, err = io.Copy(io.MultiWriter(out, bar), &stallGuard{reader: resp.Body, watchdog: watchdog})
	if err != nil {
		return fmt.Errorf("write response content failed: %v", err)
	}

	if err := out.Close(); err != nil {
		return fmt.Errorf("close temporary file failed: %v", err)
	}
	if err := os.Rename(tempPath, destPath); err != nil {
		return fmt.Errorf("move downloaded file into place failed: %v", err)
	}

	fmt.Fprintln(progress, "\n✅ Download completed:", destPath)
	return nil
}

// stallGuard 在每次有进展的读取后重置看门狗，让"慢但在动"的下载不被误杀。
type stallGuard struct {
	reader   io.Reader
	watchdog *time.Timer
}

func (g *stallGuard) Read(p []byte) (int, error) {
	n, err := g.reader.Read(p)
	if n > 0 {
		g.watchdog.Reset(stallTimeout)
	}
	return n, err
}
