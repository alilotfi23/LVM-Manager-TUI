// Package model holds the plain data types shared between the lvm package
// (which populates them from real system state) and the ui package (which
// displays them). It has no dependency on exec/tview/anything else.
package model

import "fmt"

// PhysicalVolume mirrors a row from `pvs`.
type PhysicalVolume struct {
	Name      string
	VGName    string
	UUID      string
	Attr      string
	SizeBytes float64
	FreeBytes float64
}

// LogicalVolume mirrors a row from `lvs`, enriched with filesystem info from lsblk.
type LogicalVolume struct {
	Name       string
	VGName     string
	UUID       string
	Attr       string
	Path       string // e.g. /dev/vg_system/root
	SizeBytes  float64
	FSType     string // "" if unknown / no filesystem
	MountPoint string // "" if not mounted
	FSUsed     float64
	FSSize     float64
	HasFSInfo  bool
	Pool, SegmentType, Origin, DataPercent, MetadataPercent string
}

// VolumeGroup mirrors a row from `vgs`, with attached PVs/LVs.
type VolumeGroup struct {
	Name        string
	UUID        string
	Attr        string
	SizeBytes   float64
	FreeBytes   float64
	ExtentSize  float64 // bytes
	ExtentCount int64
	FreeCount   int64
	PVCount     int
	LVCount     int
	SnapCount   int
	Tags        string
	PVs         []PhysicalVolume
	LVs         []LogicalVolume
}

// Status derives a Healthy/Warning/Critical label from vg_attr and free space.
func (vg VolumeGroup) Status() string {
	// 'p' in vg_attr[3] position means one or more PVs are missing (partial VG).
	if len(vg.Attr) > 3 && vg.Attr[3] == 'p' {
		return "Critical"
	}
	if vg.SizeBytes > 0 {
		freePct := vg.FreeBytes / vg.SizeBytes * 100
		if freePct < 10 {
			return "Warning"
		}
	}
	return "Healthy"
}

func (vg VolumeGroup) UsedBytes() float64 { return vg.SizeBytes - vg.FreeBytes }

func (vg VolumeGroup) UsedPercent() float64 {
	if vg.SizeBytes == 0 {
		return 0
	}
	return vg.UsedBytes() / vg.SizeBytes * 100
}

func (vg VolumeGroup) AllocCount() int64 { return vg.ExtentCount - vg.FreeCount }

// Job represents one executed (or executing) LVM action, shown in the Jobs panel.
type Job struct {
	Name    string
	Status  string // "Running", "Completed", "Failed"
	Output  string
	Started string
}

// LogEntry represents a single line in the Logs panel.
type LogEntry struct {
	Time  string
	Level string // INFO, WARN, ERROR
	Msg   string
}

// HumanBytes formats a byte count as a human-readable size string (GiB/TiB/MiB).
func HumanBytes(b float64) string {
	switch {
	case b >= 1<<40:
		return fmt.Sprintf("%.2f TiB", b/(1<<40))
	case b >= 1<<30:
		return fmt.Sprintf("%.2f GiB", b/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.2f MiB", b/(1<<20))
	default:
		return fmt.Sprintf("%.0f B", b)
	}
}

// CapacityBar renders a textual gradient-style progress bar. Percent is
// clamped to [0, 100] for both the rendered bar and the displayed text.
func CapacityBar(percent float64, width int) string {
	displayPct := percent
	if displayPct > 100 {
		displayPct = 100
	}
	if displayPct < 0 {
		displayPct = 0
	}
	filled := int(displayPct / 100 * float64(width))
	if filled > width {
		filled = width
	}
	if filled < 0 {
		filled = 0
	}
	bar := ""
	color := "[#5fff87]"
	if displayPct >= 90 { color = "[#ff5f5f]" } else if displayPct >= 75 { color = "[#ffd75f]" }
	for i := 0; i < width; i++ {
		if i < filled {
			bar += color + "█[-]"
		} else {
			bar += "[#2a2f3a]█[-]"
		}
	}
	return fmt.Sprintf("%s %5.1f%%", bar, displayPct)
}

// Status reports known LVM flags, not physical disk health.
func (pv PhysicalVolume) Status() string {
	if len(pv.Attr) < 3 { return "Unknown" }
	if pv.Attr[2] == 'm' { return "Missing" }
	if pv.Attr[1] == 'x' { return "Exported" }
	if pv.Attr[0] != 'a' { return "Not allocatable" }
	return "Allocatable"
}
