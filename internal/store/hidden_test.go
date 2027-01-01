package store

import (
	"path/filepath"
	"testing"
)

func TestHiddenRowsSurviveReopen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "clog.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetHidden("mission:m1", true); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	st, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	hidden, err := st.HiddenIDs()
	if err != nil || !hidden["mission:m1"] {
		t.Fatalf("hidden %+v %v", hidden, err)
	}
	if err := st.SetHidden("mission:m1", false); err != nil {
		t.Fatal(err)
	}
	hidden, err = st.HiddenIDs()
	if err != nil || hidden["mission:m1"] {
		t.Fatalf("still hidden %+v %v", hidden, err)
	}
}
