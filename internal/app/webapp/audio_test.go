package webapp

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestAudioHandlerUniqueMissingPathsBoundStateAndLogs(t *testing.T) {
	h := newAudioHandler(t.TempDir())
	logs := captureLogs(t, func() {
		var wg sync.WaitGroup
		for i := range audioLogLimit * 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				name := fmt.Sprintf("%s%d.mp3", strings.Repeat("x", 4096), i)
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, audioURLPrefix+name, nil))
				if rec.Code != http.StatusNotFound {
					t.Errorf("missing file status = %d", rec.Code)
				}
			}()
		}
		wg.Wait()
	})
	if len(h.logged) != audioLogLimit || logs != audioLogLimit {
		t.Fatalf("retained keys = %d, logs = %d; want %d each", len(h.logged), logs, audioLogLimit)
	}
}
