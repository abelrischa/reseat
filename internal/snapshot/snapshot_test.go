package snapshot

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func sample() Snapshot {
	return Snapshot{
		Version: Version,
		SavedAt: time.Date(2026, 12, 27, 19, 0, 0, 0, time.UTC),
		Apps: []App{
			{Class: "zen", Workspace: 1, Desktop: "zen.desktop"},
			{Class: "my-tool", Workspace: 6, Command: "my-tool --flag"},
		},
	}
}

func mustSave(t *testing.T, s Store, name string) {
	t.Helper()
	if err := s.Save(name, sample(), false); err != nil {
		t.Fatal(err)
	}
}

func TestSaveThenLoad(t *testing.T) {
	// The folder does not exist yet, as on a first run.
	s := Store{Dir: filepath.Join(t.TempDir(), "reseat")}
	mustSave(t, s, "work")

	got, err := s.Load("work")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, sample()) {
		t.Errorf("got %+v, want %+v", got, sample())
	}
	data, err := os.ReadFile(filepath.Join(s.Dir, "work.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "\n  \"version\": 1,\n") {
		t.Errorf("file is not indented JSON:\n%s", data)
	}
}

func TestSaveRefusesExisting(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	mustSave(t, s, "work")

	changed := sample()
	changed.Apps = changed.Apps[:1]
	if err := s.Save("work", changed, false); !errors.Is(err, ErrExists) {
		t.Fatalf("got %v, want ErrExists", err)
	}
	if got, _ := s.Load("work"); len(got.Apps) != 2 {
		t.Error("a refused save changed the snapshot")
	}
	if err := s.Save("work", changed, true); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Load("work"); len(got.Apps) != 1 {
		t.Error("force did not replace the snapshot")
	}
}

func TestSaveLeavesNoTempFiles(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	mustSave(t, s, "work")

	files, err := os.ReadDir(s.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Name() != "work.json" {
		t.Errorf("unexpected files: %v", files)
	}
}

func TestValidName(t *testing.T) {
	for _, name := range []string{"work", "my-desk_2"} {
		if err := ValidName(name); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	for _, name := range []string{"", "../x", "a b", "-x", "a/b", "work\n"} {
		if ValidName(name) == nil {
			t.Errorf("%q was accepted", name)
		}
	}
}

func TestMethodsRejectBadNames(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	if s.Save("../x", sample(), true) == nil {
		t.Error("Save accepted ../x")
	}
	if _, err := s.Load("../x"); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("Load: got %v, want a bad name error", err)
	}
	if err := s.Delete("../x"); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("Delete: got %v, want a bad name error", err)
	}
}

func TestLoadMissing(t *testing.T) {
	if _, err := (Store{Dir: t.TempDir()}).Load("work"); !errors.Is(err, ErrNotFound) {
		t.Errorf("got %v, want ErrNotFound", err)
	}
}

func TestLoadInvalid(t *testing.T) {
	tests := map[string]string{
		"bad JSON":        `{"version": 1,`,
		"unknown version": `{"version": 2, "apps": []}`,
		"workspace zero":  `{"version": 1, "apps": [{"class": "zen", "workspace": 0}]}`,
		"no apps":         `{"version": 1, "apps": []}`,
		"mistyped key":    `{"version": 1, "apps": [{"class": "x", "workspace": 1, "comand": "x"}]}`,
	}
	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			s := Store{Dir: t.TempDir()}
			path := filepath.Join(s.Dir, "work.json")
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Load("work"); err == nil || !strings.Contains(err.Error(), path) {
				t.Errorf("got %v, want an error naming %s", err, path)
			}
		})
	}
}

func TestListKeepsBrokenFiles(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	mustSave(t, s, "work")
	if err := os.WriteFile(filepath.Join(s.Dir, "broken.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "broken" || got[1].Name != "work" {
		t.Fatalf("got %+v, want broken and work", got)
	}
	if got[0].Err == nil {
		t.Error("the broken file has no error")
	}
	if !reflect.DeepEqual(got[1].Apps, sample().Apps) || !got[1].SavedAt.Equal(sample().SavedAt) || got[1].Err != nil {
		t.Errorf("wrong details: %+v", got[1])
	}
}

func TestListWithoutFolder(t *testing.T) {
	got, err := (Store{Dir: filepath.Join(t.TempDir(), "missing")}).List()
	if err != nil || len(got) != 0 {
		t.Errorf("got %v, %v; want nothing", got, err)
	}
}

func TestDelete(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	mustSave(t, s, "work")
	if err := s.Delete("work"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("work"); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete: got %v, want ErrNotFound", err)
	}
}
