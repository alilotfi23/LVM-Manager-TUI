// Package lvm talks to the real system: it shells out to vgs/pvs/lvs/lsblk
// to read state, and to lvcreate/lvextend/lvremove/etc. to mutate it.
package lvm

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"lvmtui/internal/model"
)

// lvmReport mirrors the top-level structure that vgs/pvs/lvs emit with
// `--reportformat json`: {"report":[{"vg":[...]}]} (key is "vg"/"pv"/"lv").
type lvmReport struct {
	Report []map[string][]map[string]string `json:"report"`
}

// runReport runs `<cmd> --reportformat json --units b --nosuffix -o <fields>`
// and returns the rows as []map[string]string (all lvm report values come
// back as JSON strings regardless of underlying type, per lvm2's own docs).
func runReport(cmd string, fields []string) ([]map[string]string, error) {
	if _, err := exec.LookPath(cmd); err != nil {
		return nil, fmt.Errorf("%s not found on PATH — is lvm2 installed?", cmd)
	}
	args := []string{
		"--reportformat", "json",
		"--units", "b",
		"--nosuffix",
		"-o", strings.Join(fields, ","),
	}
	out, err := exec.Command(cmd, args...).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("%s failed: %s", cmd, msg)
	}

	var rep lvmReport
	if jsonErr := json.Unmarshal(out, &rep); jsonErr != nil {
		return nil, fmt.Errorf("%s returned unparseable output: %v", cmd, jsonErr)
	}
	if len(rep.Report) == 0 {
		return nil, nil
	}
	// The report key is the singular of the command name: vgs -> vg, pvs -> pv, lvs -> lv.
	key := strings.TrimSuffix(cmd, "s")
	return rep.Report[0][key], nil
}

func parseFloat(s string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f
}

func parseInt(s string) int64 {
	i, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return i
}

// IsRoot reports whether the process is running with root privileges.
// Most lvm2 commands require this to read/write volume metadata.
func IsRoot() bool {
	return os.Geteuid() == 0
}

// lsblkEntry holds the fields we care about from `lsblk -J`.
type lsblkEntry struct {
	Name       string       `json:"name"`
	KName      string       `json:"kname"`
	FSType     string       `json:"fstype"`
	MountPoint string       `json:"mountpoint"`
	FSUsed     flexibleNumber       `json:"fsused"`
	FSSize     flexibleNumber       `json:"fssize"`
	Children   []lsblkEntry `json:"children"`
}

type lsblkOutput struct {
	BlockDevices []lsblkEntry `json:"blockdevices"`
}

// fsInfoByKName walks `lsblk -J -b -o NAME,KNAME,FSTYPE,MOUNTPOINT,FSUSED,FSSIZE`
// and indexes entries by kernel device name (e.g. "dm-0"), which is what an
// LV's device-mapper symlink resolves to.
func fsInfoByKName() (map[string]lsblkEntry, error) {
	result := map[string]lsblkEntry{}
	if _, err := exec.LookPath("lsblk"); err != nil {
		return result, fmt.Errorf("lsblk not found on PATH")
	}
	out, err := exec.Command("lsblk", "-J", "-b",
		"-o", "NAME,KNAME,FSTYPE,MOUNTPOINT,FSUSED,FSSIZE").Output()
	if err != nil {
		return result, fmt.Errorf("lsblk failed: %v", err)
	}
	var parsed lsblkOutput
	if err := json.Unmarshal(out, &parsed); err != nil {
		return result, fmt.Errorf("lsblk returned unparseable output: %v", err)
	}
	var walk func(entries []lsblkEntry)
	walk = func(entries []lsblkEntry) {
		for _, e := range entries {
			result[e.KName] = e
			if len(e.Children) > 0 {
				walk(e.Children)
			}
		}
	}
	walk(parsed.BlockDevices)
	return result, nil
}

// resolveKName resolves a device path (e.g. /dev/vg_system/root, which is a
// symlink) down to its kernel device name (e.g. "dm-0").
func resolveKName(devicePath string) (string, error) {
	real, err := filepath.EvalSymlinks(devicePath)
	if err != nil {
		return "", err
	}
	return filepath.Base(real), nil
}

// LoadVolumeGroups queries vgs, pvs, and lvs, joins them together, enriches
// LVs with filesystem info from lsblk, and returns the full picture.
func LoadVolumeGroups() ([]model.VolumeGroup, error) {
	vgRows, err := runReport("vgs", []string{
		"vg_name", "vg_uuid", "vg_attr", "vg_size", "vg_free",
		"vg_extent_size", "vg_extent_count", "vg_free_count",
		"pv_count", "lv_count", "snap_count", "vg_tags",
	})
	if err != nil {
		return nil, err
	}

	vgByName := map[string]*model.VolumeGroup{}
	var order []string
	for _, r := range vgRows {
		vg := model.VolumeGroup{
			Name:        r["vg_name"],
			UUID:        r["vg_uuid"],
			Attr:        r["vg_attr"],
			SizeBytes:   parseFloat(r["vg_size"]),
			FreeBytes:   parseFloat(r["vg_free"]),
			ExtentSize:  parseFloat(r["vg_extent_size"]),
			ExtentCount: parseInt(r["vg_extent_count"]),
			FreeCount:   parseInt(r["vg_free_count"]),
			PVCount:     int(parseInt(r["pv_count"])),
			LVCount:     int(parseInt(r["lv_count"])),
			SnapCount:   int(parseInt(r["snap_count"])),
			Tags:        r["vg_tags"],
		}
		vgByName[vg.Name] = &vg
		order = append(order, vg.Name)
	}

	pvRows, err := runReport("pvs", []string{
		"pv_name", "vg_name", "pv_uuid", "pv_attr", "pv_size", "pv_free",
	})
	if err != nil {
		return nil, err
	}
	for _, r := range pvRows {
		pv := model.PhysicalVolume{
			Name:      r["pv_name"],
			VGName:    r["vg_name"],
			UUID:      r["pv_uuid"],
			Attr:      r["pv_attr"],
			SizeBytes: parseFloat(r["pv_size"]),
			FreeBytes: parseFloat(r["pv_free"]),
		}
		if vg, ok := vgByName[pv.VGName]; ok {
			vg.PVs = append(vg.PVs, pv)
		}
	}

	lvRows, err := runReport("lvs", []string{
		"lv_name", "vg_name", "lv_uuid", "lv_attr", "lv_size", "lv_path", "pool_lv", "segtype", "origin", "data_percent", "metadata_percent",
	})
	if err != nil {
		return nil, err
	}

	fsInfo, fsErr := fsInfoByKName() // best-effort; ignore error, just skip enrichment

	seenLV := make(map[string]bool)
	for _, r := range lvRows {
		key := r["lv_uuid"]
		if key == "" { key = r["vg_name"] + "/" + r["lv_name"] }
		if seenLV[key] { continue }
		seenLV[key] = true
		lv := model.LogicalVolume{
			Name:      r["lv_name"],
			VGName:    r["vg_name"],
			UUID:      r["lv_uuid"],
			Attr:      r["lv_attr"],
			SizeBytes: parseFloat(r["lv_size"]),
			Path:      r["lv_path"],
			Pool: r["pool_lv"], SegmentType: r["segtype"], Origin: r["origin"], DataPercent: r["data_percent"], MetadataPercent: r["metadata_percent"],
		}
		if fsErr == nil && lv.Path != "" {
			if kname, err := resolveKName(lv.Path); err == nil {
				if entry, ok := fsInfo[kname]; ok {
					lv.FSType = entry.FSType
					lv.MountPoint = entry.MountPoint
					lv.FSUsed = parseFloat(string(entry.FSUsed))
					lv.FSSize = parseFloat(string(entry.FSSize))
					lv.HasFSInfo = entry.FSSize != "" && entry.FSUsed != "" && lv.FSSize > 0
				}
			}
		}
		if vg, ok := vgByName[lv.VGName]; ok {
			vg.LVs = append(vg.LVs, lv)
		}
	}

	vgs := make([]model.VolumeGroup, 0, len(order))
	for _, name := range order {
		vgs = append(vgs, *vgByName[name])
	}
	return vgs, nil
}

type flexibleNumber string

func (n *flexibleNumber) UnmarshalJSON(b []byte) error {
	if string(b) == "null" { *n = ""; return nil }
	var s string
	if len(b) > 0 && b[0] == '"' {
		if err := json.Unmarshal(b, &s); err != nil { return err }
	} else { s = string(b) }
	if s != "" { if _, err := strconv.ParseFloat(s, 64); err != nil { return err } }
	*n = flexibleNumber(s)
	return nil
}
