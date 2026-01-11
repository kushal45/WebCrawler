package storage

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

// FileSystemAdapter implements ports.StorageService using the local disk.
// CAPABILITY: Cheap, simple, inspectable storage for MVP.
type FileSystemAdapter struct {
	BasePath string
}

// NewFileSystemAdapter creates the adapter and ensures the directory exists.
func NewFileSystemAdapter(basePath string) (*FileSystemAdapter, error) {
	// 1. "mkdir -p" logic to ensure we have a place to write.
	if err := os.MkdirAll(basePath, 0755); err != nil {
		return nil, fmt.Errorf("failed to create storage directory %s: %w", basePath, err)
	}
	return &FileSystemAdapter{BasePath: basePath}, nil
}

// Save writes the data to a file and returns the relative path.
// Note: We ignore the context here because os.WriteFile doesn't support it,
// but we keep the signature matching the Interface for future S3 compatibility.
func (fs *FileSystemAdapter) Save(ctx context.Context, filename string, data []byte) (string, error) {
	fullPath := filepath.Join(fs.BasePath, filename)

	// 2. Write the file (0644 = readable by user/group, writable by user)
	if err := os.WriteFile(fullPath, data, 0644); err != nil {
		return "", fmt.Errorf("failed to write file %s: %w", filename, err)
	}

	// 3. Return the ID/Path. In a real blob store, this might be an S3 Key.
	return filename, nil
}

// Get reads the file back.
func (fs *FileSystemAdapter) Get(ctx context.Context, path string) ([]byte, error) {
	fullPath := filepath.Join(fs.BasePath, path)

	data, err := os.ReadFile(fullPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read file %s: %w", fullPath, err)
	}
	return data, nil
}
