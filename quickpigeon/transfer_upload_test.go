package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type failingReader struct {
	data []byte
	read bool
}

type blockingReader struct {
	started chan struct{}
	release <-chan struct{}
	data    []byte
	read    bool
	once    sync.Once
}

func (r *blockingReader) Read(p []byte) (int, error) {
	if r.read {
		return 0, io.EOF
	}
	r.once.Do(func() { close(r.started) })
	<-r.release
	r.read = true
	return copy(p, r.data), nil
}

func (r *failingReader) Read(p []byte) (int, error) {
	if !r.read {
		r.read = true
		return copy(p, r.data), errors.New("injected read failure")
	}
	return 0, io.EOF
}

func testOfferPath(dst, rel string, expected int64) *Offer {
	return &Offer{targets: map[string]targetInfo{
		rel: {Dst: dst, Expected: expected},
	}}
}

func testOffer(dst string, expected int64) *Offer {
	return testOfferPath(dst, "file.bin", expected)
}

func TestSaveStreamCompleteAndIncomplete(t *testing.T) {
	t.Run("complete writes final file", func(t *testing.T) {
		dir := t.TempDir()
		dst := filepath.Join(dir, "file.bin")
		app := &App{}
		result, err := app.saveStream(testOffer(dst, 5), "file.bin", strings.NewReader("hello"), "sender", "127.0.0.1", "", false, true)
		if err != nil {
			t.Fatal(err)
		}
		if result.Name != "file.bin" || result.Size != 5 || result.Pending {
			t.Fatalf("unexpected result: %+v", result)
		}
		got, err := os.ReadFile(dst)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != "hello" {
			t.Fatalf("final content = %q", got)
		}
		if _, err := os.Stat(dst + partialSuffix); !os.IsNotExist(err) {
			t.Fatalf("partial file remains: %v", err)
		}
		if len(app.files) != 1 {
			t.Fatalf("file history count = %d, want 1", len(app.files))
		}
	})

	t.Run("short body preserves existing final file and partial bytes", func(t *testing.T) {
		dir := t.TempDir()
		dst := filepath.Join(dir, "file.bin")
		if err := os.WriteFile(dst, []byte("previous"), 0o644); err != nil {
			t.Fatal(err)
		}
		app := &App{}
		_, err := app.saveStream(testOffer(dst, 5), "file.bin", strings.NewReader("abc"), "sender", "127.0.0.1", "", false, true)
		if err == nil {
			t.Fatal("expected short-body error")
		}
		final, readErr := os.ReadFile(dst)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if string(final) != "previous" {
			t.Fatalf("existing final file changed: %q", final)
		}
		partialPath := filepath.Join(dir, "file (1).bin") + partialSuffix
		partial, readErr := os.ReadFile(partialPath)
		if readErr != nil {
			t.Fatalf("partial file not preserved: %v", readErr)
		}
		if string(partial) != "abc" {
			t.Fatalf("partial content = %q, want abc", partial)
		}
		if len(app.files) != 0 {
			t.Fatalf("failed upload recorded %d files", len(app.files))
		}
	})
}

func TestSaveStreamInterruptedBodyPreservesPartial(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "file.bin")
	app := &App{}
	_, err := app.saveStream(testOffer(dst, -1), "file.bin", &failingReader{data: []byte("part")}, "sender", "127.0.0.1", "", false, true)
	if err == nil {
		t.Fatal("expected injected reader error")
	}
	partial, readErr := os.ReadFile(dst + partialSuffix)
	if readErr != nil {
		t.Fatalf("partial file not preserved: %v", readErr)
	}
	if string(partial) != "part" {
		t.Fatalf("partial content = %q, want part", partial)
	}
	if _, statErr := os.Stat(dst); !os.IsNotExist(statErr) {
		t.Fatalf("incomplete data became a final file: %v", statErr)
	}
}

func TestSaveStreamChunkFinalizationAndResume(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "file.bin")
	app := &App{}
	off := testOffer(dst, 5)
	result, err := app.saveStream(off, "file.bin", strings.NewReader("hel"), "sender", "127.0.0.1", "", true, false)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Pending || result.Size != 3 {
		t.Fatalf("intermediate chunk result = %+v", result)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatalf("intermediate chunk created final file: %v", err)
	}
	result, err = app.saveStream(off, "file.bin", strings.NewReader("lo"), "sender", "127.0.0.1", "3", true, true)
	if err != nil {
		t.Fatal(err)
	}
	if result.Pending || !result.Resumed || result.Size != 5 {
		t.Fatalf("final chunk result = %+v", result)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hello" {
		t.Fatalf("resumed content = %q, want hello", got)
	}
}

func TestSaveStreamInvalidResumeOffsetPreservesPartial(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "file.bin")
	if err := os.WriteFile(dst+partialSuffix, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	app := &App{}
	_, err := app.saveStream(testOffer(dst, 3), "file.bin", strings.NewReader("new"), "sender", "127.0.0.1", "6", false, true)
	if err == nil {
		t.Fatal("expected mismatched resume offset to fail")
	}
	gotPartial, err := os.ReadFile(dst + partialSuffix)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotPartial) != "stale" {
		t.Fatalf("mismatched request changed partial bytes: %q", gotPartial)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatalf("mismatched request created final file: %v", err)
	}
}

func TestSaveStreamConcurrentSameTargetIsSerialized(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "file.bin")
	app := &App{}
	off := testOffer(dst, 5)
	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	firstDone := make(chan error, 1)
	go func() {
		_, err := app.saveStream(off, "file.bin", &blockingReader{
			started: firstStarted, release: releaseFirst, data: []byte("first"),
		}, "sender", "127.0.0.1", "0", false, true)
		firstDone <- err
	}()
	select {
	case <-firstStarted:
	case <-time.After(time.Second):
		t.Fatal("first upload did not start reading")
	}

	secondStarted := make(chan struct{})
	secondDone := make(chan error, 1)
	go func() {
		_, err := app.saveStream(off, "file.bin", &blockingReader{
			started: secondStarted, release: closedSignal(), data: []byte("world"),
		}, "sender", "127.0.0.1", "0", false, true)
		secondDone <- err
	}()
	select {
	case <-secondStarted:
		close(releaseFirst)
		<-firstDone
		<-secondDone
		t.Fatal("second request entered the body before the first target completed")
	case <-time.After(100 * time.Millisecond):
	}
	close(releaseFirst)
	if err := <-firstDone; err != nil {
		t.Fatal(err)
	}
	if err := <-secondDone; err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "first" {
		t.Fatalf("serialized final content = %q, want first request's complete data", got)
	}
}

func TestSaveStreamConcurrentSymlinkAliasIsSerialized(t *testing.T) {
	dir := t.TempDir()
	realDir := filepath.Join(dir, "real")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	aliasDir := filepath.Join(dir, "alias")
	if err := os.Symlink(realDir, aliasDir); err != nil {
		t.Skipf("directory symlinks are unavailable: %v", err)
	}

	app := &App{}
	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	firstDone := make(chan error, 1)
	firstTarget := filepath.Join(realDir, "file.bin")
	go func() {
		_, err := app.saveStream(testOffer(firstTarget, 5), "file.bin", &blockingReader{
			started: firstStarted, release: releaseFirst, data: []byte("first"),
		}, "sender", "127.0.0.1", "0", false, true)
		firstDone <- err
	}()
	select {
	case <-firstStarted:
	case <-time.After(time.Second):
		t.Fatal("first upload did not start reading")
	}

	secondStarted := make(chan struct{})
	secondDone := make(chan error, 1)
	secondTarget := filepath.Join(aliasDir, "file.bin")
	go func() {
		_, err := app.saveStream(testOffer(secondTarget, 5), "file.bin", &blockingReader{
			started: secondStarted, release: closedSignal(), data: []byte("world"),
		}, "sender", "127.0.0.1", "0", false, true)
		secondDone <- err
	}()
	select {
	case <-secondStarted:
		close(releaseFirst)
		<-firstDone
		<-secondDone
		t.Fatal("symlink alias entered the body before the first target completed")
	case <-time.After(100 * time.Millisecond):
	}

	close(releaseFirst)
	if err := <-firstDone; err != nil {
		t.Fatal(err)
	}
	if err := <-secondDone; err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(firstTarget)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "first" {
		t.Fatalf("serialized final content = %q, want first request's complete data", got)
	}
}

func TestTargetLockKeyCaseAliasesShareLock(t *testing.T) {
	dir := t.TempDir()
	lower := filepath.Join(dir, "file.bin")
	upper := filepath.Join(dir, "FILE.BIN")
	if targetLockKey(lower) != targetLockKey(upper) {
		t.Fatalf("case aliases have different lock keys: %q != %q", targetLockKey(lower), targetLockKey(upper))
	}
}

func TestSaveStreamConcurrentUnicodeNameAliasesShareDirectoryLock(t *testing.T) {
	dir := t.TempDir()
	app := &App{}
	firstTarget := filepath.Join(dir, "é.bin")
	secondTarget := filepath.Join(dir, "e\u0301.bin")
	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	firstDone := make(chan error, 1)
	go func() {
		_, err := app.saveStream(testOfferPath(firstTarget, "é.bin", 5), "é.bin", &blockingReader{
			started: firstStarted, release: releaseFirst, data: []byte("first"),
		}, "sender", "127.0.0.1", "0", false, true)
		firstDone <- err
	}()
	select {
	case <-firstStarted:
	case <-time.After(time.Second):
		t.Fatal("first Unicode-name upload did not start reading")
	}

	secondStarted := make(chan struct{})
	secondDone := make(chan error, 1)
	go func() {
		_, err := app.saveStream(testOfferPath(secondTarget, "e\u0301.bin", 5), "e\u0301.bin", &blockingReader{
			started: secondStarted, release: closedSignal(), data: []byte("world"),
		}, "sender", "127.0.0.1", "0", false, true)
		secondDone <- err
	}()
	select {
	case <-secondStarted:
		close(releaseFirst)
		<-firstDone
		<-secondDone
		t.Fatal("Unicode-equivalent basename entered the body before the first target completed")
	case <-time.After(100 * time.Millisecond):
	}

	close(releaseFirst)
	if err := <-firstDone; err != nil {
		t.Fatal(err)
	}
	if err := <-secondDone; err != nil {
		t.Fatal(err)
	}
}

func closedSignal() <-chan struct{} {
	ch := make(chan struct{})
	close(ch)
	return ch
}

func TestSaveStreamDuplicateFinalDoesNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "file.bin")
	app := &App{}
	off := testOffer(dst, 5)
	if _, err := app.saveStream(off, "file.bin", strings.NewReader("first"), "sender", "127.0.0.1", "0", false, true); err != nil {
		t.Fatal(err)
	}
	result, err := app.saveStream(off, "file.bin", strings.NewReader("other"), "sender", "127.0.0.1", "0", false, true)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Resumed || result.Size != 5 {
		t.Fatalf("duplicate completion result = %+v", result)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "first" {
		t.Fatalf("duplicate request overwrote completed file: %q", got)
	}
}

func TestUploadBodyLimitReturns413AndPreservesExistingFile(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "file.bin")
	if err := os.WriteFile(dst, []byte("previous"), 0o644); err != nil {
		t.Fatal(err)
	}
	off := testOffer(dst, 3)
	off.ID = "offer"
	off.Files = []OfferFile{{Path: "file.bin", Size: 3}}
	off.status = "accepted"
	app := &App{offers: map[string]*Offer{"offer": off}}
	req := httptest.NewRequest(http.MethodPost, "/api/upload?offer=offer", strings.NewReader("four"))
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-QP-Rel", "file.bin")
	req.Header.Set("X-QP-Offset", "0")
	req.RemoteAddr = "127.0.0.1:1234"
	resp := httptest.NewRecorder()
	app.handleUpload(resp, req)
	if resp.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413; body=%s", resp.Code, resp.Body.String())
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "previous" {
		t.Fatalf("oversize request changed existing file: %q", got)
	}
}

func TestHandleOfferBoundsBodyPathSizeAndPendingCount(t *testing.T) {
	t.Run("body", func(t *testing.T) {
		app := &App{saveDir: t.TempDir()}
		req := httptest.NewRequest(http.MethodPost, "/api/offer", strings.NewReader(strings.Repeat(" ", int(maxOfferBodyBytes)+1)))
		req.RemoteAddr = "127.0.0.1:1234"
		resp := httptest.NewRecorder()
		app.handleOffer(resp, req)
		if resp.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("status = %d, want 413", resp.Code)
		}
	})
	t.Run("relative path", func(t *testing.T) {
		app := &App{saveDir: t.TempDir()}
		longPath := strings.Repeat(strings.Repeat("鸽", 30)+"/", 15) + strings.Repeat("鸽", 30)
		body, err := json.Marshal(map[string]any{"files": []OfferFile{{Name: "file.bin", Path: longPath, Size: 1}}})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/offer", bytes.NewReader(body))
		req.RemoteAddr = "127.0.0.1:1234"
		resp := httptest.NewRecorder()
		app.handleOffer(resp, req)
		if resp.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400; body=%s", resp.Code, resp.Body.String())
		}
	})
	t.Run("declared size", func(t *testing.T) {
		app := &App{saveDir: t.TempDir()}
		body, err := json.Marshal(map[string]any{"files": []OfferFile{{Name: "file.bin", Path: "file.bin", Size: maxOfferTotalBytes + 1}}})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/offer", bytes.NewReader(body))
		req.RemoteAddr = "127.0.0.1:1234"
		resp := httptest.NewRecorder()
		app.handleOffer(resp, req)
		if resp.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("status = %d, want 413; body=%s", resp.Code, resp.Body.String())
		}
	})
	t.Run("file count", func(t *testing.T) {
		app := &App{saveDir: t.TempDir()}
		files := make([]OfferFile, maxOfferFiles+1)
		for i := range files {
			files[i] = OfferFile{Name: "file.bin", Path: "file.bin", Size: 0}
		}
		body, err := json.Marshal(map[string]any{"files": files})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/offer", bytes.NewReader(body))
		req.RemoteAddr = "127.0.0.1:1234"
		resp := httptest.NewRecorder()
		app.handleOffer(resp, req)
		if resp.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("status = %d, want 413; body=%s", resp.Code, resp.Body.String())
		}
	})
	t.Run("pending count", func(t *testing.T) {
		app := &App{saveDir: t.TempDir(), offers: make(map[string]*Offer)}
		for i := 0; i < maxPendingOffers; i++ {
			off := &Offer{ID: string(rune('a' + i)), Created: time.Now().Unix(), status: "pending", hook: make(chan string, 1)}
			app.offers[off.ID] = off
		}
		body := []byte(`{"files":[{"name":"file.bin","path":"file.bin","size":0}]}`)
		req := httptest.NewRequest(http.MethodPost, "/api/offer", bytes.NewReader(body))
		req.RemoteAddr = "127.0.0.1:1234"
		resp := httptest.NewRecorder()
		app.handleOffer(resp, req)
		if resp.Code != http.StatusTooManyRequests {
			t.Fatalf("status = %d, want 429; body=%s", resp.Code, resp.Body.String())
		}
		if _, err := os.Stat(filepath.Join(app.saveDir, "file.bin")); !os.IsNotExist(err) {
			t.Fatalf("rejected offer created target path: stat err=%v", err)
		}
	})
}

func TestReserveOfferSlotCapsConcurrentAdmission(t *testing.T) {
	app := &App{offers: make(map[string]*Offer)}
	var admitted atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < maxPendingOffers*4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if app.reserveOfferSlot() != 0 {
				admitted.Add(1)
			}
		}()
	}
	wg.Wait()
	if got := admitted.Load(); got != maxPendingOffers {
		t.Fatalf("admitted reservations = %d, want %d", got, maxPendingOffers)
	}
	app.offersMu.Lock()
	reservations := len(app.offerReservations)
	app.offersMu.Unlock()
	if reservations != maxPendingOffers {
		t.Fatalf("stored reservations = %d, want %d", reservations, maxPendingOffers)
	}
}

func TestHandleUploadCapsConcurrentRequests(t *testing.T) {
	off := &Offer{ID: "offer", status: "accepted"}
	app := &App{offers: map[string]*Offer{"offer": off}, uploads: maxConcurrentUploads}
	req := httptest.NewRequest(http.MethodPost, "/api/upload?offer=offer", strings.NewReader(""))
	req.RemoteAddr = "127.0.0.1:1234"
	resp := httptest.NewRecorder()
	app.handleUpload(resp, req)
	if resp.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", resp.Code)
	}
}

func TestAddOfferCapsRetainedRecords(t *testing.T) {
	app := &App{offers: make(map[string]*Offer)}
	for i := 0; i < maxOfferRecords; i++ {
		id := string(rune('a' + i))
		app.offers[id] = &Offer{ID: id, Created: time.Now().Unix(), status: "accepted"}
	}
	if app.addOffer(&Offer{ID: "new", Created: time.Now().Unix(), status: "pending"}) {
		t.Fatal("accepted a new offer after retained-record limit")
	}
	if len(app.offers) != maxOfferRecords {
		t.Fatalf("retained offer count = %d, want %d", len(app.offers), maxOfferRecords)
	}
}

func TestScheduleBodyCloseStopsBlockedRead(t *testing.T) {
	reader, writer := io.Pipe()
	defer writer.Close()
	expired, stop := scheduleBodyClose(reader, 20*time.Millisecond)
	defer stop()
	done := make(chan error, 1)
	go func() {
		_, err := reader.Read(make([]byte, 1))
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("blocked read completed without a body or timeout")
		}
		if !isClosed(expired) {
			t.Fatal("timeout did not record its cause")
		}
	case <-time.After(time.Second):
		t.Fatal("upload timeout did not close a blocked body")
	}
}
