package dao

import (
	"path/filepath"
	"testing"
)

func TestUserDataDirIn(t *testing.T) {
	home := t.TempDir()
	t.Setenv("GKILL_HOME", home)
	cases := []struct{ directory, userID, want string }{
		{"$GKILL_HOME/datas", "testuser", filepath.Join(home, "datas", "testuser")},
		{"", "testuser", ""},
		{"$GKILL_HOME/datas", "", ""},
		{"$GKILL_HOME/datas", "../testuser", ""},
	}
	for _, c := range cases {
		if got := UserDataDirIn(c.directory, c.userID); got != c.want {
			t.Errorf("UserDataDirIn(%q, %q) = %q, want %q", c.directory, c.userID, got, c.want)
		}
	}
}
