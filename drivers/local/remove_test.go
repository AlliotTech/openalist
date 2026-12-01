package local

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/AlliotTech/openalist/internal/model"
)

func TestRemoveDeletesThumbnailCache(t *testing.T) {
	root := t.TempDir()
	cacheDir := t.TempDir()
	filePath := filepath.Join(root, "image.jpg")
	if err := os.WriteFile(filePath, []byte("image"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := &Local{Addition: Addition{ThumbCacheFolder: cacheDir, RecycleBinPath: "delete permanently"}}
	cachePath := d.thumbCachePath(filePath)
	if err := os.WriteFile(cachePath, []byte("thumb"), 0o600); err != nil {
		t.Fatal(err)
	}
	obj := &model.Object{Path: filePath, Name: "image.jpg"}
	if err := d.Remove(context.Background(), obj); err != nil {
		t.Fatalf("Remove returned error: %v", err)
	}
	if _, err := os.Stat(cachePath); !os.IsNotExist(err) {
		t.Fatalf("thumbnail cache still exists: %v", err)
	}
}

func TestThumbCachePathDisabled(t *testing.T) {
	if got := (&Local{}).thumbCachePath("/tmp/image.jpg"); got != "" {
		t.Fatalf("thumbCachePath = %q, want empty", got)
	}
}

func TestCopyForMovePreservesRelativeSymlink(t *testing.T) {
	root := t.TempDir()
	srcPath := filepath.Join(root, "source")
	dstPath := filepath.Join(root, "recycle", "source")
	if err := os.Mkdir(srcPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcPath, "data"), []byte("data"), 0o666); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("data", filepath.Join(srcPath, "link")); err != nil {
		t.Skipf("symlinks are unavailable: %v", err)
	}

	driver := &Local{mkdirPerm: 0o755}
	if err := driver.copyForMove(srcPath, dstPath); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(srcPath); err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(filepath.Join(dstPath, "link"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "data" {
		t.Fatalf("expected data through moved relative symlink, got %q", content)
	}
}

func TestCopyForMoveHandlesReadOnlyDirectory(t *testing.T) {
	root := t.TempDir()
	srcPath := filepath.Join(root, "source")
	dstPath := filepath.Join(root, "recycle", "source")
	if err := os.Mkdir(srcPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcPath, "data"), []byte("data"), 0o666); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(srcPath, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(srcPath, 0o755)
	defer os.Chmod(dstPath, 0o755) // copied dir is 0555 too, or TempDir cleanup cannot remove it

	driver := &Local{mkdirPerm: 0o755}
	if err := driver.copyForMove(srcPath, dstPath); err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(filepath.Join(dstPath, "data"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "data" {
		t.Fatalf("expected copied file content, got %q", content)
	}
	info, err := os.Stat(dstPath)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o555 {
		t.Fatalf("expected destination mode 0555, got %o", info.Mode().Perm())
	}
}

func TestCopyForMovePreservesModTime(t *testing.T) {
	root := t.TempDir()
	srcPath := filepath.Join(root, "source")
	dstPath := filepath.Join(root, "recycle", "source")
	filePath := filepath.Join(srcPath, "data")
	if err := os.Mkdir(srcPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filePath, []byte("data"), 0o666); err != nil {
		t.Fatal(err)
	}
	fileTime := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	dirTime := time.Date(2021, 6, 7, 8, 9, 10, 0, time.UTC)
	if err := os.Chtimes(filePath, fileTime, fileTime); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(srcPath, dirTime, dirTime); err != nil {
		t.Fatal(err)
	}

	driver := &Local{mkdirPerm: 0o755}
	if err := driver.copyForMove(srcPath, dstPath); err != nil {
		t.Fatal(err)
	}

	for path, want := range map[string]time.Time{
		filepath.Join(dstPath, "data"): fileTime,
		dstPath:                        dirTime,
	} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if !info.ModTime().Equal(want) {
			t.Fatalf("expected %s mod time %v, got %v", path, want, info.ModTime())
		}
	}
}
