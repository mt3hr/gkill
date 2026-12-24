package gkill_options

import (
	"runtime"
	"testing"
	"time"
)

func TestDefaults(t *testing.T) {
	for _, tt := range []struct {
		name      string
		got, want any
	}{
		{"GkillHomeDir", GkillHomeDir, "$HOME/gkill"},
		{"ConfigDir", ConfigDir, "$HOME/gkill/configs"},
		{"CacheDir", CacheDir, "$HOME/gkill/caches"},
		{"LogDir", LogDir, "$HOME/gkill/logs"},
		{"SkillsDir", SkillsDir, "$HOME/gkill/skills"},
		{"ToolsDir", ToolsDir, "$HOME/gkill/tools"},
		{"IsCacheInMemory", IsCacheInMemory, true},
		{"DisableTLSForce", DisableTLSForce, false},
		{"GoroutinePool", GoroutinePool, runtime.NumCPU()},
		{"CacheClearCountLimit", CacheClearCountLimit, int64(3000)},
		{"CacheUpdateDuration", CacheUpdateDuration, time.Minute},
		{"ServerAddress", ServerAddress, ""},
	} {
		if tt.got != tt.want {
			t.Errorf("%s = %v, want %v", tt.name, tt.got, tt.want)
		}
	}
}

func TestResolveServerAddress(t *testing.T) {
	defer func() { ServerAddress = "" }()

	ServerAddress = ""
	if got := ResolveServerAddress(":9999"); got != ":9999" {
		t.Errorf("ResolveServerAddress(:9999) = %q, want :9999", got)
	}

	ServerAddress = "127.0.0.1:53271"
	if got := ResolveServerAddress(":9999"); got != "127.0.0.1:53271" {
		t.Errorf("ResolveServerAddress(:9999) = %q, want 127.0.0.1:53271", got)
	}

	ServerAddress = ""
	if got := ResolveServerAddress(":9999"); got != ":9999" {
		t.Errorf("ResolveServerAddress(:9999) = %q, want :9999 after reset", got)
	}
}

func TestServerAddressPortSuffix(t *testing.T) {
	defer func() { ServerAddress = "" }()

	testCases := []struct {
		override   string
		configured string
		want       string
	}{
		{"", ":9999", ":9999"},
		{"127.0.0.1:53271", ":9999", ":53271"},
		{":53271", ":9999", ":53271"},
		{"[::1]:53271", ":9999", ":53271"},
		{"invalid", ":9999", "invalid"},
	}
	for _, testCase := range testCases {
		ServerAddress = testCase.override
		if got := ServerAddressPortSuffix(testCase.configured); got != testCase.want {
			t.Errorf("ServerAddressPortSuffix(%q) with override %q = %q, want %q", testCase.configured, testCase.override, got, testCase.want)
		}
	}
}

func TestIDFIgnoreNotEmpty(t *testing.T) {
	if len(IDFIgnore) == 0 {
		t.Error("IDFIgnore should not be empty")
	}
}

func TestCachePointers(t *testing.T) {
	// All cache pointers should point to IsCacheInMemory
	ptrs := []*bool{
		CacheKmemoReps, CacheKCReps, CacheURLogReps, CacheNlogReps,
		CacheTimeIsReps, CacheMiReps, CacheLantanaReps, CacheIDFKyouReps,
		CacheTagReps, CacheTextReps, CacheNotificationReps, CacheReKyouReps,
		CacheGitCommitLogReps,
	}
	for i, p := range ptrs {
		if p == nil {
			t.Errorf("cache pointer [%d] is nil", i)
			continue
		}
		if p != &IsCacheInMemory {
			t.Errorf("cache pointer [%d] does not point to IsCacheInMemory", i)
		}
	}
}
