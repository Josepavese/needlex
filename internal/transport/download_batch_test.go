package transport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/josepavese/needlex/internal/pipeline"
)

func batchTestSite(t *testing.T) *httptest.Server {
	t.Helper()
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bad" {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte("asset-" + strings.TrimPrefix(r.URL.Path, "/")))
	}))
	t.Cleanup(site.Close)
	return site
}

func runFetchBatchTestCLI(t *testing.T, r Runner, args ...string) pipeline.DownloadBatchResult {
	t.Helper()
	var out, errOut bytes.Buffer
	code := r.runFetch(args, &out, &errOut)
	if code != 1 {
		t.Fatalf("batch exit code = %d (1 means a completed batch with failed items), stderr=%s", code, errOut.String())
	}
	var result pipeline.DownloadBatchResult
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatalf("decode batch result: %v\n%s", err, out.String())
	}
	return result
}

func TestFetchCLIBatchReportsItemsInInputOrder(t *testing.T) {
	site := batchTestSite(t)
	r := NewRunner()
	r.storeRoot = t.TempDir()
	result := runFetchBatchTestCLI(t, r,
		site.URL+"/first", site.URL+"/bad", site.URL+"/last")
	if result.Schema != pipeline.DownloadBatchSchemaV1 || len(result.Items) != 3 {
		t.Fatalf("batch result = %+v, want three rows", result)
	}
	urls := []string{"/first", "/bad", "/last"}
	for index, item := range result.Items {
		if item.Index != index || !strings.HasSuffix(item.URL, urls[index]) {
			t.Fatalf("item %d = %+v, want input order", index, item)
		}
	}
	if result.Items[1].Outcome != pipeline.DownloadBatchFailed || result.Items[1].Code != pipeline.DownloadErrorHTTPStatus {
		t.Fatalf("failed item = %+v, want an http_status outcome", result.Items[1])
	}
	if result.Downloaded != 2 || result.Failed != 1 {
		t.Fatalf("counts = %d/%d, want 2 downloaded and 1 failed", result.Downloaded, result.Failed)
	}
}

func TestFetchBatchRejectsOversizeAndPerRequestOptions(t *testing.T) {
	site := batchTestSite(t)
	r := NewRunner()
	r.storeRoot = t.TempDir()
	var out, errOut bytes.Buffer
	oversize := make([]string, 0, pipeline.MaxDownloadBatchItems+1)
	for index := 0; index <= pipeline.MaxDownloadBatchItems; index++ {
		oversize = append(oversize, fmt.Sprintf("%s/a%d", site.URL, index))
	}
	if code := r.runFetch(oversize, &out, &errOut); code != 2 {
		t.Fatalf("oversize exit code = %d, want 2; stderr=%s", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := r.runFetch([]string{site.URL + "/a", site.URL + "/b", "--out-dir", t.TempDir() + "/x"}, &out, &errOut); code != 2 {
		t.Fatalf("out-dir batch exit code = %d, want 2; stderr=%s", code, errOut.String())
	}
	if !strings.Contains(errOut.String(), "single-URL form") {
		t.Fatalf("diagnostic = %q, want single-form guidance", errOut.String())
	}
}

func TestFetchMCPBatchReportsKindAndRows(t *testing.T) {
	site := batchTestSite(t)
	r := NewRunner()
	r.storeRoot = t.TempDir()
	payload := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"web_fetch","arguments":{"urls":[%q,%q]}}}`, site.URL+"/ok", site.URL+"/bad")
	r.stdin = strings.NewReader(payload)
	var stdout, stderr bytes.Buffer
	if code := r.Run([]string{"mcp"}, &stdout, &stderr); code != 0 {
		t.Fatalf("MCP failed: %d, %s", code, &stderr)
	}
	var response struct {
		Result struct {
			StructuredContent struct {
				Kind          string                       `json:"kind"`
				DownloadBatch pipeline.DownloadBatchResult `json:"download_batch"`
			}
		}
	}
	if err := json.Unmarshal(stdout.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	content := response.Result.StructuredContent
	if content.Kind != "raw_download_batch" || len(content.DownloadBatch.Items) != 2 {
		t.Fatalf("MCP batch = %s", &stdout)
	}
	if content.DownloadBatch.Items[0].Outcome != pipeline.DownloadBatchDownloaded ||
		content.DownloadBatch.Items[1].Outcome != pipeline.DownloadBatchFailed {
		t.Fatalf("MCP rows = %+v", content.DownloadBatch.Items)
	}
}

func TestFetchMCPRejectsUrlAndUrlsTogether(t *testing.T) {
	r := NewRunner()
	r.storeRoot = t.TempDir()
	r.stdin = strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"web_fetch","arguments":{"url":"https://example.com","urls":["https://example.com/a","https://example.com/b"]}}}`)
	var stdout, stderr bytes.Buffer
	if code := r.Run([]string{"mcp"}, &stdout, &stderr); code != 0 {
		t.Fatalf("MCP failed: %d, %s", code, &stderr)
	}
	if !strings.Contains(stdout.String(), "exactly one of url or urls") {
		t.Fatalf("response = %s, want the exclusive-or guidance", &stdout)
	}
}
