package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type failingReader struct {
	data []byte
	read bool
}

func (r *failingReader) Read(p []byte) (int, error) {
	if !r.read {
		r.read = true
		return copy(p, r.data), errors.New("injected read failure")
	}
	return 0, io.EOF
}

func testOffer(dst string, expected int64) *Offer {
	return &Offer{targets: map[string]targetInfo{
		"file.bin": {Dst: dst, Expected: expected},
	}}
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
		partial, readErr := os.ReadFile(dst + partialSuffix)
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

func TestSaveStreamInvalidResumeOffsetRestartsSafely(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "file.bin")
	if err := os.WriteFile(dst+partialSuffix, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	app := &App{}
	result, err := app.saveStream(testOffer(dst, 3), "file.bin", strings.NewReader("new"), "sender", "127.0.0.1", "6", false, true)
	if err != nil {
		t.Fatal(err)
	}
	if result.Resumed || result.Size != 3 {
		t.Fatalf("result = %+v, want fresh 3-byte save", result)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new" {
		t.Fatalf("content = %q, want new", got)
	}
}
