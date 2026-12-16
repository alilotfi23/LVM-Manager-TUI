package model

import (
	"strings"
	"testing"
)

func TestHumanBytes(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{0, "0 B"},
		{512, "512 B"},
		{1 << 20, "1.00 MiB"},
		{1<<20 + 512*1024, "1.50 MiB"},
		{1 << 30, "1.00 GiB"},
		{1.5 * (1 << 30), "1.50 GiB"},
		{1 << 40, "1.00 TiB"},
	}
	for _, c := range cases {
		got := HumanBytes(c.in)
		if got != c.want {
			t.Errorf("HumanBytes(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestCapacityBar(t *testing.T) {
	tests := []float64{-10, 0, 1, 50, 99.9, 100, 150}
	for _, pct := range tests {
		bar := CapacityBar(pct, 20)
		if bar == "" {
			t.Errorf("CapacityBar(%v) returned empty string", pct)
		}
		wantSuffix := ""
		switch pct {
		case 0:
			wantSuffix = "0.0%"
		case 100, 150:
			wantSuffix = "100.0%"
		}
		if wantSuffix != "" && !strings.Contains(bar, wantSuffix) {
			t.Errorf("CapacityBar(%v) = %q, want it to contain %q", pct, bar, wantSuffix)
		}
	}
}

func TestVolumeGroupUsedAndPercent(t *testing.T) {
	vg := VolumeGroup{SizeBytes: 1000, FreeBytes: 250}
	if got := vg.UsedBytes(); got != 750 {
		t.Errorf("UsedBytes() = %v, want 750", got)
	}
	if got := vg.UsedPercent(); got != 75 {
		t.Errorf("UsedPercent() = %v, want 75", got)
	}

	empty := VolumeGroup{SizeBytes: 0, FreeBytes: 0}
	if got := empty.UsedPercent(); got != 0 {
		t.Errorf("UsedPercent() on zero-size VG = %v, want 0 (no divide-by-zero)", got)
	}
}

func TestVolumeGroupAllocCount(t *testing.T) {
	vg := VolumeGroup{ExtentCount: 1000, FreeCount: 200}
	if got := vg.AllocCount(); got != 800 {
		t.Errorf("AllocCount() = %v, want 800", got)
	}
}

func TestVolumeGroupStatus(t *testing.T) {
	cases := []struct {
		name string
		vg   VolumeGroup
		want string
	}{
		{
			name: "healthy: plenty of free space, no missing PVs",
			vg:   VolumeGroup{Attr: "wz--n-", SizeBytes: 1000, FreeBytes: 300},
			want: "Healthy",
		},
		{
			name: "warning: free space under 10%",
			vg:   VolumeGroup{Attr: "wz--n-", SizeBytes: 1000, FreeBytes: 40},
			want: "Warning",
		},
		{
			name: "warning: exactly at the boundary just under 10%",
			vg:   VolumeGroup{Attr: "wz--n-", SizeBytes: 1000, FreeBytes: 99},
			want: "Warning",
		},
		{
			name: "healthy: just at 10% free (not under)",
			vg:   VolumeGroup{Attr: "wz--n-", SizeBytes: 1000, FreeBytes: 100},
			want: "Healthy",
		},
		{
			name: "critical: partial flag set, even with lots of free space",
			vg:   VolumeGroup{Attr: "wz-pn-", SizeBytes: 1000, FreeBytes: 900},
			want: "Critical",
		},
		{
			name: "healthy: zero-size VG doesn't divide by zero or crash",
			vg:   VolumeGroup{Attr: "wz--n-", SizeBytes: 0, FreeBytes: 0},
			want: "Healthy",
		},
		{
			name: "healthy: attr shorter than 2 chars doesn't panic",
			vg:   VolumeGroup{Attr: "w", SizeBytes: 1000, FreeBytes: 500},
			want: "Healthy",
		},
		{
			name: "healthy: empty attr doesn't panic",
			vg:   VolumeGroup{Attr: "", SizeBytes: 1000, FreeBytes: 500},
			want: "Healthy",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.vg.Status(); got != c.want {
				t.Errorf("Status() = %q, want %q", got, c.want)
			}
		})
	}
}
