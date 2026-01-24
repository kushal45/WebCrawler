package storage

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// FileSystemAdapter implements ports.StorageService using the local disk.
// Features: gzip compression for HTML files to save ~70-80% disk space.
type FileSystemAdapter struct {
	BasePath string
}

// NewFileSystemAdapter creates the adapter and ensures the directory exists.
func NewFileSystemAdapter(basePath string) (*FileSystemAdapter, error) {
	// mkdir -p logic to ensure we have a place to write
	if err := os.MkdirAll(basePath, 0755); err != nil {
		return nil, fmt.Errorf("failed to create storage directory %s: %w", basePath, err)
	}
	return &FileSystemAdapter{BasePath: basePath}, nil
}

// Save writes the data to a file with gzip compression and returns the relative path.
// The filename will have .gz appended automatically.
func (fs *FileSystemAdapter) Save(ctx context.Context, filename string, data []byte) (string, error) {
	// Add .gz extension if not present
	if !strings.HasSuffix(filename, ".gz") {
		filename = filename + ".gz"
	}

	fullPath := filepath.Join(fs.BasePath, filename)

	// Create file
	file, err := os.Create(fullPath)
	if err != nil {
		return "", fmt.Errorf("failed to create file %s: %w", filename, err)
	}
	defer file.Close()

	// Wrap in gzip writer
	gzipWriter := gzip.NewWriter(file)
	defer gzipWriter.Close()

	// Write compressed data
	_, err = gzipWriter.Write(data)
	if err != nil {
		return "", fmt.Errorf("failed to write compressed data to %s: %w", filename, err)
	}

	// Flush to ensure all data is written
	if err := gzipWriter.Flush(); err != nil {
		return "", fmt.Errorf("failed to flush gzip writer for %s: %w", filename, err)
	}

	return filename, nil
}

// Get reads and decompresses the file.
// Automatically handles both compressed (.gz) and uncompressed files for backwards compatibility.
func (fs *FileSystemAdapter) Get(ctx context.Context, path string) ([]byte, error) {
	fullPath := filepath.Join(fs.BasePath, path)

	file, err := os.Open(fullPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open file %s: %w", fullPath, err)
	}
	defer file.Close()

	// Check if file is gzipped
	if strings.HasSuffix(path, ".gz") {
		// Decompress
		gzipReader, gzipErr := gzip.NewReader(file)
		if gzipErr != nil {
			return nil, fmt.Errorf("failed to create gzip reader for %s: %w", fullPath, gzipErr)
		}
		defer gzipReader.Close()

		var buf bytes.Buffer
		_, err = io.Copy(&buf, gzipReader)
		if err != nil {
			return nil, fmt.Errorf("failed to decompress %s: %w", fullPath, err)
		}

		return buf.Bytes(), nil
	}

	// Read uncompressed file (backwards compatibility)
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("failed to read file %s: %w", fullPath, err)
	}

	return data, nil
}
