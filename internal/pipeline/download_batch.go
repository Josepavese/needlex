package pipeline

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/josepavese/needlex/internal/platform"
)

const (
	// MaxDownloadBatchItems bounds one batch call. Together with the
	// concurrency ceiling and the per-item byte budget this is the total
	// resource budget of a batch: at most this many items, at most
	// MaxDownloadBatchConcurrency transfers in flight, each bounded by its
	// own max_bytes and the single-download timeout.
	MaxDownloadBatchItems = 8
	// MaxDownloadBatchConcurrency is the small overlap ceiling for a batch.
	MaxDownloadBatchConcurrency = 4
	// DownloadBatchSchemaV1 identifies the stable batch result contract.
	DownloadBatchSchemaV1 = "needlex.fetch.batch.v1"
)

// DownloadBatchItem is one input entry's outcome, always in input order.
// A failed item carries its stable code and discards its own files; it never
// affects the other items, so a caller can retry exactly the failed ones.
type DownloadBatchItem struct {
	Index   int             `json:"index"`
	URL     string          `json:"url"`
	Outcome string          `json:"outcome"`
	Result  *DownloadResult `json:"result,omitempty"`
	Code    string          `json:"code,omitempty"`
	Error   string          `json:"error,omitempty"`
}

// Batch item outcomes.
const (
	DownloadBatchDownloaded = "downloaded"
	DownloadBatchFailed     = "failed"
)

// DownloadBatchResult is the compact batch receipt: one row per input URL, in
// input order, with the wall time and byte spend of the whole call.
type DownloadBatchResult struct {
	Schema      string              `json:"schema"`
	Concurrency int                 `json:"concurrency"`
	Items       []DownloadBatchItem `json:"items"`
	Downloaded  int                 `json:"downloaded"`
	Failed      int                 `json:"failed"`
	TotalBytes  int64               `json:"total_bytes"`
	ElapsedMS   int64               `json:"elapsed_ms"`
}

// DownloadBatch downloads independent assets with a small bounded overlap.
// Every item runs the exact single-download contract — same network policy,
// timeout, cancellation, byte limits and per-item file cleanup — so the batch
// only adds scheduling. The result keeps input order; interruption reports the
// unfinished items as failed with code cancelled while completed items remain.
func DownloadBatch(ctx context.Context, requests []DownloadRequest, createDirectory func() (platform.DownloadDirectory, error)) (DownloadBatchResult, error) {
	result := DownloadBatchResult{Schema: DownloadBatchSchemaV1}
	if len(requests) == 0 || len(requests) > MaxDownloadBatchItems {
		return result, &DownloadError{
			Code: DownloadErrorInvalidArguments,
			Err:  fmt.Errorf("batch needs 1 to %d items, got %d", MaxDownloadBatchItems, len(requests)),
		}
	}
	started := time.Now()
	result.Concurrency = MaxDownloadBatchConcurrency
	if len(requests) < result.Concurrency {
		result.Concurrency = len(requests)
	}
	items := make([]DownloadBatchItem, len(requests))
	var (
		wg         sync.WaitGroup
		mu         sync.Mutex
		inFlight   = make(chan struct{}, result.Concurrency)
		totalBytes int64
	)
	for index := range requests {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			select {
			case inFlight <- struct{}{}:
			case <-ctx.Done():
				items[index] = failedBatchItem(index, requests[index], DownloadErrorCode(ctx.Err()), ctx.Err())
				return
			}
			defer func() { <-inFlight }()
			itemCtx, itemCancel := context.WithTimeout(ctx, DefaultDownloadTimeout)
			defer itemCancel()
			downloadResult, err := Download(itemCtx, requests[index], createDirectory)
			if err != nil {
				items[index] = failedBatchItem(index, requests[index], DownloadErrorCode(err), err)
				return
			}
			items[index] = DownloadBatchItem{
				Index:   index,
				URL:     requests[index].URL,
				Outcome: DownloadBatchDownloaded,
				Result:  &downloadResult,
			}
			mu.Lock()
			totalBytes += downloadResult.Primary.Bytes
			for _, asset := range downloadResult.Assets {
				totalBytes += asset.Bytes
			}
			mu.Unlock()
		}(index)
	}
	wg.Wait()
	result.Items = items
	for _, item := range items {
		if item.Outcome == DownloadBatchDownloaded {
			result.Downloaded++
		} else {
			result.Failed++
		}
	}
	result.TotalBytes = totalBytes
	result.ElapsedMS = time.Since(started).Milliseconds()
	return result, nil
}

func failedBatchItem(index int, request DownloadRequest, code string, err error) DownloadBatchItem {
	return DownloadBatchItem{
		Index:   index,
		URL:     request.URL,
		Outcome: DownloadBatchFailed,
		Code:    code,
		Error:   err.Error(),
	}
}
