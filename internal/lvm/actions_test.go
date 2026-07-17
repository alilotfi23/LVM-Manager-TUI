package lvm

import (
	"strings"
	"testing"
)

func TestRunLVMCmd_Success(t *testing.T) {
	dir := fakeBinDir(t)
	writeFakeBin(t, dir, "echo-ok", `echo "all good"`)

	out, err := runLVMCmd("echo-ok")
	if err != nil {
		t.Fatalf("runLVMCmd() error: %v", err)
	}
	if out != "all good" {
		t.Errorf("out = %q, want %q", out, "all good")
	}
}

func TestRunLVMCmd_Failure(t *testing.T) {
	dir := fakeBinDir(t)
	writeFakeBin(t, dir, "echo-fail", `echo "insufficient free space" >&2; exit 5`)

	_, err := runLVMCmd("echo-fail")
	if err == nil {
		t.Fatal("expected an error on nonzero exit")
	}
	if !strings.Contains(err.Error(), "insufficient free space") {
		t.Errorf("error = %q, want it to include the command's stderr", err)
	}
}

// echoArgsBin creates a fake executable under the given name that just prints
// its arguments back, space-separated — letting us assert exactly what
// arguments each action function passes to the real lvm2 tool.
func echoArgsBin(t *testing.T, dir, name string) {
	writeFakeBin(t, dir, name, `echo "$@"`)
}

func TestCreateLV_Arguments(t *testing.T) {
	dir := fakeBinDir(t)
	echoArgsBin(t, dir, "lvcreate")

	out, err := CreateLV("vg_data", "mylv", "10G")
	if err != nil {
		t.Fatalf("CreateLV() error: %v", err)
	}
	want := "-y -n mylv -L 10G vg_data"
	if out != want {
		t.Errorf("lvcreate args = %q, want %q", out, want)
	}
}

func TestExtendLV_Arguments(t *testing.T) {
	dir := fakeBinDir(t)
	echoArgsBin(t, dir, "lvextend")

	out, err := ExtendLV("/dev/vg_data/mylv", "5G")
	if err != nil {
		t.Fatalf("ExtendLV() error: %v", err)
	}
	want := "-r -L +5G /dev/vg_data/mylv"
	if out != want {
		t.Errorf("lvextend args = %q, want %q", out, want)
	}
}

func TestReduceLV_Arguments(t *testing.T) {
	dir := fakeBinDir(t)
	echoArgsBin(t, dir, "lvreduce")

	out, err := ReduceLV("/dev/vg_data/mylv", "2G")
	if err != nil {
		t.Fatalf("ReduceLV() error: %v", err)
	}
	want := "-r -y -L -2G /dev/vg_data/mylv"
	if out != want {
		t.Errorf("lvreduce args = %q, want %q", out, want)
	}
}

func TestRemoveLV_Arguments(t *testing.T) {
	dir := fakeBinDir(t)
	echoArgsBin(t, dir, "lvremove")

	out, err := RemoveLV("/dev/vg_data/mylv")
	if err != nil {
		t.Fatalf("RemoveLV() error: %v", err)
	}
	want := "-y /dev/vg_data/mylv"
	if out != want {
		t.Errorf("lvremove args = %q, want %q", out, want)
	}
}

func TestRemoveVG_Arguments(t *testing.T) {
	dir := fakeBinDir(t)
	echoArgsBin(t, dir, "vgremove")

	out, err := RemoveVG("vg_data")
	if err != nil {
		t.Fatalf("RemoveVG() error: %v", err)
	}
	want := "-y vg_data"
	if out != want {
		t.Errorf("vgremove args = %q, want %q", out, want)
	}
}

func TestSnapshotLV_Arguments(t *testing.T) {
	dir := fakeBinDir(t)
	echoArgsBin(t, dir, "lvcreate")

	out, err := SnapshotLV("/dev/vg_data/mylv", "mylv_snap", "1G")
	if err != nil {
		t.Fatalf("SnapshotLV() error: %v", err)
	}
	want := "-y -s -n mylv_snap -L 1G /dev/vg_data/mylv"
	if out != want {
		t.Errorf("lvcreate (snapshot) args = %q, want %q", out, want)
	}
}

func TestCheckVG_Arguments(t *testing.T) {
	dir := fakeBinDir(t)
	echoArgsBin(t, dir, "vgck")

	out, err := CheckVG("vg_data")
	if err != nil {
		t.Fatalf("CheckVG() error: %v", err)
	}
	if out != "vg_data" {
		t.Errorf("vgck args = %q, want %q", out, "vg_data")
	}
}

func TestChangeVGTag_Arguments(t *testing.T) {
	dir := fakeBinDir(t)
	echoArgsBin(t, dir, "vgchange")

	out, err := ChangeVGTag("vg_data", "production")
	if err != nil {
		t.Fatalf("ChangeVGTag() error: %v", err)
	}
	want := "--addtag production vg_data"
	if out != want {
		t.Errorf("vgchange args = %q, want %q", out, want)
	}
}

func TestMovePV_Arguments(t *testing.T) {
	dir := fakeBinDir(t)
	echoArgsBin(t, dir, "pvmove")

	out, err := MovePV("/dev/sdb1", "")
	if err != nil {
		t.Fatalf("MovePV() error: %v", err)
	}
	if out != "/dev/sdb1" {
		t.Errorf("pvmove args (no dest) = %q, want %q", out, "/dev/sdb1")
	}

	out, err = MovePV("/dev/sdb1", "/dev/sdc1")
	if err != nil {
		t.Fatalf("MovePV() error: %v", err)
	}
	want := "/dev/sdb1 /dev/sdc1"
	if out != want {
		t.Errorf("pvmove args (with dest) = %q, want %q", out, want)
	}
}

func TestRescanVGs_Arguments(t *testing.T) {
	dir := fakeBinDir(t)
	echoArgsBin(t, dir, "vgscan")

	out, err := RescanVGs()
	if err != nil {
		t.Fatalf("RescanVGs() error: %v", err)
	}
	if out != "" {
		t.Errorf("vgscan args = %q, want empty (no args)", out)
	}
}

// TestActionFailurePropagatesOutput checks that when a real lvm2 command
// fails (e.g. "not enough free space"), the caller sees that message rather
// than a generic error.
func TestActionFailurePropagatesOutput(t *testing.T) {
	dir := fakeBinDir(t)
	writeFakeBin(t, dir, "lvcreate", `echo "Insufficient free extents" >&2; exit 5`)

	_, err := CreateLV("vg_data", "mylv", "999999G")
	if err == nil {
		t.Fatal("expected an error when lvcreate fails")
	}
	if !strings.Contains(err.Error(), "Insufficient free extents") {
		t.Errorf("error = %q, want it to include lvcreate's stderr", err)
	}
}
