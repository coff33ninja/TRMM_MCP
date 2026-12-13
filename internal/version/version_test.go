package version

import "testing"

func TestString(t *testing.T) {
	tests := []struct {
		name                         string
		version, commit, date, dirty string
		want                         string
	}{
		{
			name:    "development defaults",
			version: "dev", commit: "unknown", date: "unknown", dirty: "unknown",
			want: "trmm-mcp dev (development build)",
		},
		{
			name:    "clean release",
			version: "1.2.3", commit: "abc1234", date: "2026-12-13T12:00:00Z", dirty: "false",
			want: "trmm-mcp 1.2.3 (abc1234, 2026-12-13T12:00:00Z)",
		},
		{
			name:    "dirty development build",
			version: "1.2.3", commit: "abc1234", date: "2026-12-13T12:00:00Z", dirty: "true",
			want: "trmm-mcp 1.2.3 (abc1234, 2026-12-13T12:00:00Z, dirty)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			Version, Commit, Date, Dirty = tt.version, tt.commit, tt.date, tt.dirty
			if got := String(); got != tt.want {
				t.Fatalf("String() = %q, want %q", got, tt.want)
			}
		})
	}
}
