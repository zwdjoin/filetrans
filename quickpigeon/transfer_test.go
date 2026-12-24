package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitizeName(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "windows path and invalid character", in: `C:\Users\alice\bad?.txt`, want: "bad_.txt"},
		{name: "trim whitespace and dots", in: "  ...report.txt...  ", want: "report.txt"},
		{name: "remove control characters", in: "a\x01b.txt", want: "ab.txt"},
		{name: "empty name gets fallback", in: ".../..", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sanitizeName(tt.in)
			if tt.want == "" {
				if !strings.HasPrefix(got, "unnamed_") {
					t.Fatalf("sanitizeName(%q) = %q, want unnamed_ fallback", tt.in, got)
				}
				return
			}
			if got != tt.want {
				t.Fatalf("sanitizeName(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestSanitizeNameBoundsUnicodeLength(t *testing.T) {
	in := strings.Repeat("鸽", 220) + ".txt"
	got := sanitizeName(in)
	if n := len([]rune(got)); n > 164 {
		t.Fatalf("sanitized name has %d runes, want at most 164", n)
	}
	if !strings.HasSuffix(got, ".txt") {
		t.Fatalf("sanitized name lost extension: %q", got)
	}
}

func TestSanitizeRelPath(t *testing.T) {
	long := make([]string, 18)
	for i := range long {
		long[i] = "d" + string(rune('a'+i))
	}
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "windows drive and traversal", in: `C:\Users\alice\..\Docs\report?.txt`, want: "Users/alice/Docs/report_.txt"},
		{name: "absolute path and dot segments", in: "/tmp/./nested//file.txt", want: "tmp/nested/file.txt"},
		{name: "empty path", in: " /.././ ", want: ""},
		{name: "unicode", in: "资料/鸽子.txt", want: "资料/鸽子.txt"},
		{name: "keeps last sixteen levels", in: strings.Join(long, "/"), want: strings.Join(long[2:], "/")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sanitizeRelPath(tt.in); got != tt.want {
				t.Fatalf("sanitizeRelPath(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestResolveTargetIn(t *testing.T) {
	tests := []struct {
		name       string
		setup      func(t *testing.T, base string)
		rel        string
		size       int64
		wantRel    string
		wantOffset int64
	}{
		{
			name: "new target starts at zero",
			rel:  "nested/file.bin", size: 5,
			wantRel: "nested/file.bin", wantOffset: 0,
		},
		{
			name: "partial target resumes at exact size",
			setup: func(t *testing.T, base string) {
				path := filepath.Join(base, "nested", "file.bin"+partialSuffix)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("abc"), 0o644); err != nil {
					t.Fatal(err)
				}
			},
			rel: "nested/file.bin", size: 5,
			wantRel: "nested/file.bin", wantOffset: 3,
		},
		{
			name: "same-size final is skipped and stale partial removed",
			setup: func(t *testing.T, base string) {
				path := filepath.Join(base, "nested", "file.bin")
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("12345"), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path+partialSuffix, []byte("stale"), 0o644); err != nil {
					t.Fatal(err)
				}
			},
			rel: "nested/file.bin", size: 5,
			wantRel: "nested/file.bin", wantOffset: 5,
		},
		{
			name: "different-size final chooses a new name",
			setup: func(t *testing.T, base string) {
				path := filepath.Join(base, "nested", "file.bin")
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
					t.Fatal(err)
				}
			},
			rel: "nested/file.bin", size: 5,
			wantRel: "nested/file (1).bin", wantOffset: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if tt.setup != nil {
				tt.setup(t, dir)
			}
			got, offset := resolveTargetIn(dir, tt.rel, tt.size)
			want := filepath.Join(dir, filepath.FromSlash(tt.wantRel))
			if got != want {
				t.Fatalf("target = %q, want %q", got, want)
			}
			if offset != tt.wantOffset {
				t.Fatalf("offset = %d, want %d", offset, tt.wantOffset)
			}
			if tt.name == "same-size final is skipped and stale partial removed" {
				if _, err := os.Stat(want + partialSuffix); !os.IsNotExist(err) {
					t.Fatalf("stale partial remains: %v", err)
				}
			}
		})
	}
}

func TestUniquePathRel(t *testing.T) {
	base := t.TempDir()
	first := filepath.Join(base, "folder", "name.txt")
	if err := os.MkdirAll(filepath.Dir(first), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(first, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := uniquePathRel(base, "folder/name.txt")
	want := filepath.Join(base, "folder", "name (1).txt")
	if got != want {
		t.Fatalf("uniquePathRel() = %q, want %q", got, want)
	}
	b, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "original" {
		t.Fatalf("existing user file changed: %q", b)
	}
}
