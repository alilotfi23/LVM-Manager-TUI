package lvm

import (
	"os"
	"strings"
	"testing"
)

func TestParseFloat(t *testing.T) {
	cases := []struct {
		in   string
		want float64
	}{
		{"123", 123},
		{" 123.5 ", 123.5},
		{"", 0},
		{"not-a-number", 0},
	}
	for _, c := range cases {
		if got := parseFloat(c.in); got != c.want {
			t.Errorf("parseFloat(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestParseInt(t *testing.T) {
	cases := []struct {
		in   string
		want int64
	}{
		{"42", 42},
		{" 42 ", 42},
		{"", 0},
		{"nope", 0},
	}
	for _, c := range cases {
		if got := parseInt(c.in); got != c.want {
			t.Errorf("parseInt(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestResolveKName(t *testing.T) {
	dir := t.TempDir()
	realDev := dir + "/dm-0"
	if err := os.WriteFile(realDev, []byte("fake device"), 0o644); err != nil {
		t.Fatal(err)
	}
	symlink := dir + "/vg_system-root"
	if err := os.Symlink(realDev, symlink); err != nil {
		t.Fatal(err)
	}

	kname, err := resolveKName(symlink)
	if err != nil {
		t.Fatalf("resolveKName() error: %v", err)
	}
	if kname != "dm-0" {
		t.Errorf("resolveKName() = %q, want %q", kname, "dm-0")
	}

	if _, err := resolveKName(dir + "/does-not-exist"); err == nil {
		t.Error("resolveKName() on a nonexistent path should return an error")
	}
}

func TestFsInfoByKName(t *testing.T) {
	dir := fakeBinDir(t)
	writeFakeBin(t, dir, "lsblk", `cat << 'JSON'
{
  "blockdevices": [
    {"name":"nvme0n1", "kname":"nvme0n1", "fstype":null, "mountpoint":null, "fsused":null, "fssize":null,
     "children": [
        {"name":"vg_system-root", "kname":"dm-0", "fstype":"ext4", "mountpoint":"/", "fsused":"66908160000", "fssize":"85899345920"},
        {"name":"vg_system-home", "kname":"dm-1", "fstype":"ext4", "mountpoint":"/home", "fsused":"105461270528", "fssize":"161061273600"}
     ]}
  ]
}
JSON
`)

	info, err := fsInfoByKName()
	if err != nil {
		t.Fatalf("fsInfoByKName() error: %v", err)
	}
	root, ok := info["dm-0"]
	if !ok {
		t.Fatalf("expected dm-0 entry in fsInfoByKName() result, got keys: %v", keysOf(info))
	}
	if root.FSType != "ext4" || root.MountPoint != "/" {
		t.Errorf("dm-0 entry = %+v, want fstype=ext4 mountpoint=/", root)
	}
	if _, ok := info["dm-1"]; !ok {
		t.Errorf("expected dm-1 entry (nested child) in fsInfoByKName() result")
	}
}

func keysOf(m map[string]lsblkEntry) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestRunReport_CommandNotFound(t *testing.T) {
	fakeBinDir(t) // ensure a clean, controlled PATH with nothing relevant on it
	_, err := runReport("definitely-not-a-real-lvm-command", []string{"vg_name"})
	if err == nil {
		t.Fatal("expected an error when the command isn't on PATH")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("error = %q, want it to mention the command wasn't found", err)
	}
}

func TestRunReport_NonZeroExit(t *testing.T) {
	dir := fakeBinDir(t)
	writeFakeBin(t, dir, "vgs", `echo "no volume groups found" >&2; exit 5`)

	_, err := runReport("vgs", []string{"vg_name"})
	if err == nil {
		t.Fatal("expected an error on nonzero exit")
	}
	if !strings.Contains(err.Error(), "no volume groups found") {
		t.Errorf("error = %q, want it to include the command's stderr", err)
	}
}

func TestRunReport_InvalidJSON(t *testing.T) {
	dir := fakeBinDir(t)
	writeFakeBin(t, dir, "vgs", `echo "this is not json"`)

	_, err := runReport("vgs", []string{"vg_name"})
	if err == nil {
		t.Fatal("expected an error on unparseable output")
	}
	if !strings.Contains(err.Error(), "unparseable") {
		t.Errorf("error = %q, want it to mention unparseable output", err)
	}
}

func TestRunReport_ParsesRows(t *testing.T) {
	dir := fakeBinDir(t)
	writeFakeBin(t, dir, "vgs", `cat << 'JSON'
{"report":[{"vg":[{"vg_name":"vg_system","vg_size":"1000"}]}]}
JSON
`)
	rows, err := runReport("vgs", []string{"vg_name", "vg_size"})
	if err != nil {
		t.Fatalf("runReport() error: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows))
	}
	if rows[0]["vg_name"] != "vg_system" {
		t.Errorf("vg_name = %q, want vg_system", rows[0]["vg_name"])
	}
}

// TestLoadVolumeGroupsEndToEnd exercises the full read path — vgs, pvs, lvs,
// and lsblk — against fake commands emitting realistic lvm2 JSON, and checks
// that VGs/PVs/LVs are joined correctly and status thresholds are applied.
func TestLoadVolumeGroupsEndToEnd(t *testing.T) {
	dir := fakeBinDir(t)

	writeFakeBin(t, dir, "vgs", `cat << 'JSON'
{"report":[{"vg":[
  {"vg_name":"vg_system","vg_uuid":"uuid-sys","vg_attr":"wz--n-","vg_size":"1099511627776","vg_free":"274877906944","vg_extent_size":"4194304","vg_extent_count":"262144","vg_free_count":"65536","pv_count":"2","lv_count":"2","snap_count":"0","vg_tags":"system,production"},
  {"vg_name":"vg_backup","vg_uuid":"uuid-bak","vg_attr":"wz--n-","vg_size":"536870912000","vg_free":"21474836480","vg_extent_size":"4194304","vg_extent_count":"128000","vg_free_count":"5120","pv_count":"1","lv_count":"1","snap_count":"0","vg_tags":"backup"}
]}]}
JSON
`)
	writeFakeBin(t, dir, "pvs", `cat << 'JSON'
{"report":[{"pv":[
  {"pv_name":"/dev/nvme0n1p3","vg_name":"vg_system","pv_uuid":"pv1","pv_attr":"a--","pv_size":"536870912000","pv_free":"137438953472"},
  {"pv_name":"/dev/sda2","vg_name":"vg_system","pv_uuid":"pv2","pv_attr":"a--","pv_size":"536870912000","pv_free":"137438953472"},
  {"pv_name":"/dev/sdb2","vg_name":"vg_backup","pv_uuid":"pv3","pv_attr":"a--","pv_size":"536870912000","pv_free":"21474836480"}
]}]}
JSON
`)
	writeFakeBin(t, dir, "lvs", `cat << 'JSON'
{"report":[{"lv":[
  {"lv_name":"root","vg_name":"vg_system","lv_uuid":"lv1","lv_attr":"-wi-ao----","lv_size":"85899345920","lv_path":"/dev/vg_system/root"},
  {"lv_name":"home","vg_name":"vg_system","lv_uuid":"lv2","lv_attr":"-wi-ao----","lv_size":"161061273600","lv_path":"/dev/vg_system/home"},
  {"lv_name":"backup","vg_name":"vg_backup","lv_uuid":"lv3","lv_attr":"-wi-ao----","lv_size":"515396075520","lv_path":"/dev/vg_backup/backup"}
]}]}
JSON
`)
	writeFakeBin(t, dir, "lsblk", `cat << 'JSON'
{"blockdevices":[
  {"name":"dm-0","kname":"dm-0","fstype":"ext4","mountpoint":"/","fsused":"66908160000","fssize":"85899345920"},
  {"name":"dm-1","kname":"dm-1","fstype":"ext4","mountpoint":"/home","fsused":"100000000000","fssize":"161061273600"},
  {"name":"dm-2","kname":"dm-2","fstype":"ext4","mountpoint":"/mnt/backup","fsused":"490000000000","fssize":"515396075520"}
]}
JSON
`)

	vgs, err := LoadVolumeGroups()
	if err != nil {
		t.Fatalf("LoadVolumeGroups() error: %v", err)
	}
	if len(vgs) != 2 {
		t.Fatalf("expected 2 VGs, got %d", len(vgs))
	}

	sys := vgs[0]
	if sys.Name != "vg_system" {
		t.Fatalf("vgs[0].Name = %q, want vg_system", sys.Name)
	}
	if len(sys.PVs) != 2 {
		t.Errorf("vg_system PVs = %d, want 2", len(sys.PVs))
	}
	if len(sys.LVs) != 2 {
		t.Errorf("vg_system LVs = %d, want 2", len(sys.LVs))
	}
	if sys.Status() != "Healthy" {
		t.Errorf("vg_system status = %q, want Healthy (25%% free)", sys.Status())
	}

	bak := vgs[1]
	if bak.Name != "vg_backup" {
		t.Fatalf("vgs[1].Name = %q, want vg_backup", bak.Name)
	}
	if bak.Status() != "Warning" {
		t.Errorf("vg_backup status = %q, want Warning (4%% free)", bak.Status())
	}

	// Filesystem enrichment: LV device paths are real symlinks in this sandbox
	// only if the test host has them; here they won't resolve (no /dev/vg_system/root
	// exists in a test environment), so HasFSInfo should gracefully be false rather
	// than error out. This documents the expected behavior on a non-LVM test host.
	for _, lv := range sys.LVs {
		if lv.HasFSInfo {
			t.Errorf("LV %s: expected HasFSInfo=false in a test sandbox with no real /dev symlinks, got true", lv.Name)
		}
	}
}

func TestLoadVolumeGroups_VgsFails(t *testing.T) {
	dir := fakeBinDir(t)
	writeFakeBin(t, dir, "vgs", `echo "permission denied, are you root?" >&2; exit 5`)

	_, err := LoadVolumeGroups()
	if err == nil {
		t.Fatal("expected an error when vgs fails")
	}
	if !strings.Contains(err.Error(), "permission denied") {
		t.Errorf("error = %q, want it to surface the underlying stderr", err)
	}
}

func TestLoadVolumeGroups_NoVolumeGroups(t *testing.T) {
	dir := fakeBinDir(t)
	writeFakeBin(t, dir, "vgs", `echo '{"report":[{"vg":[]}]}'`)
	writeFakeBin(t, dir, "pvs", `echo '{"report":[{"pv":[]}]}'`)
	writeFakeBin(t, dir, "lvs", `echo '{"report":[{"lv":[]}]}'`)

	vgs, err := LoadVolumeGroups()
	if err != nil {
		t.Fatalf("LoadVolumeGroups() error: %v", err)
	}
	if len(vgs) != 0 {
		t.Errorf("expected 0 VGs, got %d", len(vgs))
	}
}
