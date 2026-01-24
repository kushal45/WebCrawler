package integration

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"webCrawler/internal/adapters/storage"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFileSystemCompression(t *testing.T) {
	// Create temp directory for test
	tempDir := filepath.Join(os.TempDir(), "crawler_compression_test")
	defer os.RemoveAll(tempDir)

	adapter, err := storage.NewFileSystemAdapter(tempDir)
	require.NoError(t, err)

	ctx := context.Background()

	// Create large HTML content (simulate a real page)
	htmlContent := `<!DOCTYPE html>
<html>
<head>
    <title>Test Page</title>
</head>
<body>
    <h1>Lorem Ipsum</h1>
    <p>` + generateLargeText(1000) + `</p>
</body>
</html>`

	// Save compressed
	filename := "test_page.html"
	savedPath, err := adapter.Save(ctx, filename, []byte(htmlContent))
	require.NoError(t, err)
	assert.Contains(t, savedPath, ".gz", "saved file should have .gz extension")

	// Get uncompressed size
	uncompressedSize := len(htmlContent)

	// Get actual file size on disk
	fullPath := filepath.Join(tempDir, savedPath)
	fileInfo, err := os.Stat(fullPath)
	require.NoError(t, err)
	compressedSize := fileInfo.Size()

	// Verify compression ratio
	compressionRatio := float64(compressedSize) / float64(uncompressedSize)
	t.Logf("Uncompressed: %d bytes, Compressed: %d bytes, Ratio: %.2f%%",
		uncompressedSize, compressedSize, compressionRatio*100)

	assert.Less(t, compressionRatio, 0.5, "compression should reduce size by at least 50%%")
	assert.Greater(t, compressionRatio, 0.0, "compression should not result in zero bytes")

	// Read back and verify content matches
	retrieved, err := adapter.Get(ctx, savedPath)
	require.NoError(t, err)
	assert.Equal(t, htmlContent, string(retrieved), "decompressed content should match original")
}

func TestFileSystemBackwardsCompatibility(t *testing.T) {
	// Test that we can still read uncompressed files
	tempDir := filepath.Join(os.TempDir(), "crawler_compat_test")
	defer os.RemoveAll(tempDir)

	adapter, err := storage.NewFileSystemAdapter(tempDir)
	require.NoError(t, err)

	ctx := context.Background()

	// Write an uncompressed file directly (simulating old format)
	oldFilename := "old_format.html"
	oldContent := []byte("<html><body>Old Format</body></html>")
	err = os.WriteFile(filepath.Join(tempDir, oldFilename), oldContent, 0644)
	require.NoError(t, err)

	// Try to read it
	retrieved, err := adapter.Get(ctx, oldFilename)
	require.NoError(t, err)
	assert.Equal(t, oldContent, retrieved, "should read uncompressed files correctly")
}

func TestFileSystemAutoGzExtension(t *testing.T) {
	tempDir := filepath.Join(os.TempDir(), "crawler_gzext_test")
	defer os.RemoveAll(tempDir)

	adapter, err := storage.NewFileSystemAdapter(tempDir)
	require.NoError(t, err)

	ctx := context.Background()
	content := []byte("<html><body>Test</body></html>")

	// Save without .gz extension
	savedPath, err := adapter.Save(ctx, "page.html", content)
	require.NoError(t, err)
	assert.Equal(t, "page.html.gz", savedPath, "should auto-append .gz extension")

	// Save with .gz extension already
	savedPath2, err := adapter.Save(ctx, "page2.html.gz", content)
	require.NoError(t, err)
	assert.Equal(t, "page2.html.gz", savedPath2, "should not double-append .gz")
}

// Helper function to generate repetitive text for compression testing
func generateLargeText(lines int) string {
	text := ""
	for i := 0; i < lines; i++ {
		text += "Lorem ipsum dolor sit amet, consectetur adipiscing elit. " +
			"Sed do eiusmod tempor incididunt ut labore et dolore magna aliqua. "
	}
	return text
}
