package services

import (
	"testing"
	"time"
)

func TestAutomaticBackupDue(t *testing.T) {
	now := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		last     time.Time
		interval uint
		want     bool
	}{
		{name: "first backup", interval: 24, want: true},
		{name: "interval not elapsed", last: now.Add(-23 * time.Hour), interval: 24, want: false},
		{name: "interval elapsed", last: now.Add(-24 * time.Hour), interval: 24, want: true},
		{name: "legacy interval defaults to one day", last: now.Add(-23 * time.Hour), interval: 0, want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := automaticBackupDue(test.last, now, test.interval); got != test.want {
				t.Fatalf("automaticBackupDue() = %t, want %t", got, test.want)
			}
		})
	}
}

func TestAutomaticBackupShouldRun(t *testing.T) {
	now := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		state   string
		last    time.Time
		want    bool
		wantErr bool
	}{
		{"pending", now.Add(-48 * time.Hour), false, false},
		{"failed", now, true, false},
		{"complete", now, false, false},
		{"complete", now.Add(-24 * time.Hour), true, false},
		{"unknown", now, false, true},
	}
	for _, tt := range tests {
		got, err := automaticBackupShouldRun(tt.state, tt.last, now, 24)
		if got != tt.want || (err != nil) != tt.wantErr {
			t.Errorf("state %q: got %t, %v; want %t, error %t", tt.state, got, err, tt.want, tt.wantErr)
		}
	}
}
