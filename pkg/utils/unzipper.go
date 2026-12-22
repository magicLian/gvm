package utils

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Unzip 解压文件，支持 zip 和 tar.gz 格式
func Unzip(source, destination string) error {
	// Check file extension.
	if strings.HasSuffix(source, ".zip") {
		return unzipFile(source, destination)
	} else if strings.HasSuffix(source, ".tar.gz") || strings.HasSuffix(source, ".tgz") {
		return untarFile(source, destination)
	} else {
		return fmt.Errorf("unsupported file format: %s", source)
	}
}

// unzipFile 解压 zip 文件
func unzipFile(source, destination string) error {
	reader, err := zip.OpenReader(source)
	if err != nil {
		return err
	}
	defer reader.Close()

	for _, file := range reader.File {
		path := filepath.Join(destination, file.Name)

		// 创建目录
		if file.FileInfo().IsDir() {
			os.MkdirAll(path, file.Mode())
			continue
		}

		sourceFile, err := file.Open()
		if err != nil {
			return err
		}

		err = extractFile(sourceFile, path, file.Mode())
		sourceFile.Close()
		if err != nil {
			return err
		}
	}

	return nil
}

// untarFile 解压 tar.gz 文件
func untarFile(source, destination string) error {
	file, err := os.Open(source)
	if err != nil {
		return err
	}
	defer file.Close()

	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer gzipReader.Close()

	tarReader := tar.NewReader(gzipReader)

	for {
		hdr, err := tarReader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		path := filepath.Join(destination, hdr.Name)

		// 检查文件类型
		switch hdr.Typeflag {
		case tar.TypeDir:
			// 创建目录
			os.MkdirAll(path, 0755)
		case tar.TypeReg:
			// 解压文件
			if err := extractFile(tarReader, path, hdr.FileInfo().Mode()); err != nil {
				return err
			}
		}
	}
	return nil
}

// extractFile 从 r 写出单个文件，返回前关闭句柄。
// 解压 Go SDK 会产生上万个文件，Close 不能推迟到整个归档处理完，
// 否则会耗尽进程的文件描述符。
func extractFile(r io.Reader, path string, mode os.FileMode) error {
	// 确保父目录存在
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}

	destFile, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}

	if _, err := io.Copy(destFile, r); err != nil {
		destFile.Close()
		return err
	}

	return destFile.Close()
}
