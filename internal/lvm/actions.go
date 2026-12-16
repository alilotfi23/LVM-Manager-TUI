package lvm

import (
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

// runLVMCmd runs a real lvm2 command and returns combined stdout+stderr.
// These commands mutate the system and require root.
func runLVMCmd(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	out, err := cmd.CombinedOutput()
	output := strings.TrimSpace(string(out))
	if err != nil {
		if output == "" {
			output = err.Error()
		}
		return output, fmt.Errorf("%s %s: %s", name, strings.Join(args, " "), output)
	}
	return output, nil
}

// CreateLV runs: lvcreate -y -n <name> -L <size> <vgName>
// size like "10G", "500M".
func CreateLV(vgName, name, size string) (string, error) {
	return runLVMCmd("lvcreate", "-y", "-n", name, "-L", size, vgName)
}

// ExtendLV runs: lvextend -r -L +<size> <lvPath>
// -r attempts to grow the filesystem online (needs fsadm; supports ext2/3/4, xfs).
func ExtendLV(lvPath, size string) (string, error) {
	return runLVMCmd("lvextend", "-r", "-L", "+"+size, lvPath)
}

// ReduceLV runs: lvreduce -r -y -L -<size> <lvPath>
// Reducing a live filesystem is destructive if done wrong; -r shrinks the FS first when supported.
func ReduceLV(lvPath, size string) (string, error) {
	return runLVMCmd("lvreduce", "-r", "-y", "-L", "-"+size, lvPath)
}

// RemoveLV runs: lvremove -y <lvPath>
func RemoveLV(lvPath string) (string, error) {
	return runLVMCmd("lvremove", "-y", lvPath)
}

// RemoveVG runs: vgremove -y <vgName>
func RemoveVG(vgName string) (string, error) {
	return runLVMCmd("vgremove", "-y", vgName)
}

// SnapshotLV runs: lvcreate -y -s -n <snapName> -L <size> <lvPath>
func SnapshotLV(lvPath, snapName, size string) (string, error) {
	return runLVMCmd("lvcreate", "-y", "-s", "-n", snapName, "-L", size, lvPath)
}

// CheckVG runs: vgck <vgName>
func CheckVG(vgName string) (string, error) {
	return runLVMCmd("vgck", vgName)
}

// ChangeVGTag runs: vgchange --addtag <tag> <vgName>
func ChangeVGTag(vgName, tag string) (string, error) {
	return runLVMCmd("vgchange", "--addtag", tag, vgName)
}

// MovePV runs: pvmove <pvName> [destPV]
func MovePV(pvName string, destPV string) (string, error) {
	if destPV == "" {
		return runLVMCmd("pvmove", pvName)
	}
	return runLVMCmd("pvmove", pvName, destPV)
}

// RescanVGs runs: vgscan
func RescanVGs() (string, error) {
	return runLVMCmd("vgscan")
}

var validName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.+-]*$`)
var validSize = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?[bBkKmMgGtTpPeE]$`)

func CreateThinPool(vg, name, size string) (string, error) {
	if !validName.MatchString(vg) || !validName.MatchString(name) || !validSize.MatchString(size) { return "", fmt.Errorf("invalid pool name or size") }
	return runLVMCmd("lvcreate", "--type", "thin-pool", "-L", size, "-n", name, vg)
}

func CreateThinLV(vg, pool, name, size string) (string, error) {
	if !validName.MatchString(vg) || !validName.MatchString(pool) || !validName.MatchString(name) || !validSize.MatchString(size) { return "", fmt.Errorf("invalid thin volume name or size") }
	return runLVMCmd("lvcreate", "-V", size, "-T", vg+"/"+pool, "-n", name)
}

func SnapshotThinLV(path, name string) (string, error) {
	if !strings.HasPrefix(path, "/dev/") || !validName.MatchString(name) { return "", fmt.Errorf("invalid snapshot target") }
	return runLVMCmd("lvcreate", "-s", "-n", name, path)
}
