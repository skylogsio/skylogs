package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"RAFT_Service/internal/app"
)

func TestHasRaftData(t *testing.T) {
	cases := []struct {
		name        string
		files, dirs []string
		want        bool
	}{
		{name: "empty"},
		{name: "unrelated files", files: []string{"notes.txt", "other.db", "meta.json", "state.bin"}},
		{name: "empty snapshots", dirs: []string{"snapshots/1-10-123"}},
		{name: "unrelated snapshot files", files: []string{"snapshots/readme.txt", "snapshots/1-10-123/notes.txt"}},
		{name: "directories named like databases", dirs: []string{"raft-log.db", "raft-stable.db"}},
		{name: "log only", files: []string{"raft-log.db"}, want: true},
		{name: "stable only", files: []string{"raft-stable.db"}, want: true},
		{name: "snapshot metadata only", files: []string{"snapshots/1-10-123/meta.json"}, want: true},
		{name: "snapshot state only", files: []string{"snapshots/1-10-123/state.bin"}, want: true},
		{name: "unfinished snapshot", files: []string{"snapshots/1-10-123.tmp/state.bin"}, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			for _, name := range tc.dirs {
				if err := os.MkdirAll(filepath.Join(dir, name), 0755); err != nil {
					t.Fatal(err)
				}
			}
			for _, name := range tc.files {
				path := filepath.Join(dir, name)
				if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, nil, 0644); err != nil {
					t.Fatal(err)
				}
			}
			got, err := app.HasRaftData(dir)
			if err != nil || got != tc.want {
				t.Fatalf("got (%v,%v), want %v", got, err, tc.want)
			}
		})
	}
}

func TestHasRaftDataMissingDirectory(t *testing.T) {
	got, err := app.HasRaftData(filepath.Join(t.TempDir(), "missing"))
	if err != nil || got {
		t.Fatalf("got (%v,%v)", got, err)
	}
}

func TestHasRaftDataReportsScanErrors(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "snapshots"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := app.HasRaftData(dir); err == nil {
		t.Fatal("expected directory scan error")
	}
}
