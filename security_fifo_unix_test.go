//go:build unix

package feedparser_test

import (
	"context"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	feedparser "github.com/bowerbird-si/laravel-go-feed-parser"
)

func TestSecurityFileCacheRefusesFIFO(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	fc, err := feedparser.NewFileCache(dir)
	if err != nil {
		t.Fatalf("NewFileCache: %v", err)
	}

	fifoKey := "fifo-key"
	fifoPath := filepath.Join(dir, feedparser.DefaultCacheNameFilter(fifoKey)+".spc")
	if err := syscall.Mkfifo(fifoPath, 0o600); err != nil {
		t.Skipf("mkfifo unavailable: %v", err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, ok, err := fc.Get(context.Background(), fifoKey); ok || err == nil {
			t.Errorf("FileCache.Get accepted FIFO: ok=%v err=%v", ok, err)
		}
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("FileCache.Get blocked on FIFO")
	}
}
