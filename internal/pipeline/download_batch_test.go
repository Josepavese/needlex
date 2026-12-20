package pipeline

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/josepavese/needlex/internal/platform"
)

func batchTestDirectory(t *testing.T) func() (platform.DownloadDirectory, error) {
	t.Helper()
	root := t.TempDir()
	return func() (platform.DownloadDirectory, error) {
		return platform.NewDownloadDirectory(root, "")
	}
}

func TestDownloadBatchOverlapsTransfers(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(700 * time.Millisecond)
		_, _ = w.Write([]byte("asset-" + strings.TrimPrefix(r.URL.Path, "/")))
	}))
	defer site.Close()
	requests := []DownloadRequest{
		{URL: site.URL + "/a"},
		{URL: site.URL + "/b"},
	}
	started := time.Now()
	result, err := DownloadBatch(context.Background(), requests, batchTestDirectory(t))
	elapsed := time.Since(started)
	if err != nil {
		t.Fatalf("batch: %v", err)
	}
	if result.Schema != DownloadBatchSchemaV1 || result.Downloaded != 2 || result.Failed != 0 {
		t.Fatalf("batch result = %+v, want two downloads", result)
	}
	// Sequential transfers would need at least 1400ms; overlapping ones finish
	// with one response time of margin.
	if elapsed >= 1200*time.Millisecond {
		t.Fatalf("batch took %v, want overlapping transfers below the sequential 1400ms", elapsed)
	}
	if result.ElapsedMS <= 0 || result.TotalBytes <= 0 {
		t.Fatalf("batch result = %+v, want elapsed and byte spend", result)
	}
	if result.Concurrency < 2 {
		t.Fatalf("concurrency = %d, want at least 2 for two items", result.Concurrency)
	}
}

func TestDownloadBatchIsolatesFailuresInInputOrder(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bad" {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte("asset-" + strings.TrimPrefix(r.URL.Path, "/")))
	}))
	defer site.Close()
	requests := []DownloadRequest{
		{URL: site.URL + "/first"},
		{URL: site.URL + "/bad"},
		{URL: site.URL + "/last"},
	}
	result, err := DownloadBatch(context.Background(), requests, batchTestDirectory(t))
	if err != nil {
		t.Fatalf("batch: %v", err)
	}
	if len(result.Items) != 3 || result.Downloaded != 2 || result.Failed != 1 {
		t.Fatalf("batch result = %+v, want 2 downloaded and 1 failed", result)
	}
	for index, item := range result.Items {
		if item.Index != index || item.URL != requests[index].URL {
			t.Fatalf("item %d = %+v, want input order preserved", index, item)
		}
	}
	if result.Items[1].Outcome != DownloadBatchFailed || result.Items[1].Code != DownloadErrorHTTPStatus || result.Items[1].Result != nil {
		t.Fatalf("failed item = %+v, want an explicit http_status outcome without files", result.Items[1])
	}
	for _, index := range []int{0, 2} {
		item := result.Items[index]
		if item.Outcome != DownloadBatchDownloaded || item.Result == nil {
			t.Fatalf("item %d = %+v, want a usable download", index, item)
		}
		if _, err := os.Stat(item.Result.Primary.Path); err != nil {
			t.Fatalf("item %d file %q unusable: %v", index, item.Result.Primary.Path, err)
		}
	}
}

func TestDownloadBatchBoundsTheCall(t *testing.T) {
	if _, err := DownloadBatch(context.Background(), nil, batchTestDirectory(t)); err == nil {
		t.Fatal("an empty batch was accepted")
	} else if code := DownloadErrorCode(err); code != DownloadErrorInvalidArguments {
		t.Fatalf("empty batch code = %q, want %q", code, DownloadErrorInvalidArguments)
	}
	over := make([]DownloadRequest, MaxDownloadBatchItems+1)
	if _, err := DownloadBatch(context.Background(), over, batchTestDirectory(t)); err == nil {
		t.Fatal("an oversized batch was accepted")
	} else if code := DownloadErrorCode(err); code != DownloadErrorInvalidArguments {
		t.Fatalf("oversized batch code = %q, want %q", code, DownloadErrorInvalidArguments)
	}
}

func TestDownloadBatchCancellationDiscardsItemFiles(t *testing.T) {
	release := make(chan struct{})
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		<-release
		_, _ = w.Write([]byte("late"))
	}))
	defer site.Close()
	defer close(release)
	root := t.TempDir()
	created := make(chan string, 1)
	createDirectory := func() (platform.DownloadDirectory, error) {
		directory, err := platform.NewDownloadDirectory(root, "")
		if err == nil {
			created <- directory.Path()
		}
		return directory, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(150 * time.Millisecond)
		cancel()
	}()
	result, err := DownloadBatch(ctx, []DownloadRequest{{URL: site.URL + "/slow"}}, createDirectory)
	if err != nil {
		t.Fatalf("batch: %v", err)
	}
	item := result.Items[0]
	if item.Outcome != DownloadBatchFailed || item.Code != DownloadErrorCancelled {
		t.Fatalf("interrupted item = %+v, want failed with code cancelled", item)
	}
	path := <-created
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Fatalf("interrupted item directory %q still exists; cleanup must discard it", path)
	}
}
