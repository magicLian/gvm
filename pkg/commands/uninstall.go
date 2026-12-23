package commands

import (
	"fmt"
	"gvm/pkg/config"
	"os"
	"path/filepath"
	"runtime"
)

// Uninstall Uninstall specified Go version.
func Uninstall(version string) {
	fmt.Printf("Uninstalling Go %s...\n", version)

	// Get GVM root directory.
	gvmRoot := config.GetGvmRoot()
	goVersionDir := filepath.Join(gvmRoot, "versions", version)

	// Check if version is installed.
	if _, err := os.Stat(goVersionDir); os.IsNotExist(err) {
		fmt.Printf("Go %s is not installed.\n", version)
		return
	}

	// Check if version is currently used.
	currentVersion := GetCurrentVersion()
	if currentVersion == version {
		fmt.Printf("Cannot uninstall the currently used version: %s\n", version)
		fmt.Println("Please switch to another version first using 'gvm use'.")
		return
	}

	// Remove version directory.
	if err := os.RemoveAll(goVersionDir); err != nil {
		fmt.Printf("Uninstallation failed: %v\n", err)
		return
	}

	// 归档只是下载缓存，一并删掉，否则每个卸载过的版本仍占着 70-80MB。
	// 放在版本目录删除成功之后：版本还在时把缓存删了，用户就得白重下一遍。
	archive := filepath.Join(gvmRoot, "archives", buildDownloadFileName(version, runtime.GOOS, runtime.GOARCH))
	if err := os.Remove(archive); err != nil && !os.IsNotExist(err) {
		fmt.Printf("Remove cached archive failed: %v\n", err)
	}

	fmt.Printf("Go %s uninstalled successfully!\n", version)
}
