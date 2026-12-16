package lvm

import (
	"encoding/json"
	"testing"
)

func TestFlexibleFilesystemNumbers(t *testing.T) {
	for _, raw := range []string{`{"fsused":123,"fssize":456}`, `{"fsused":"123","fssize":"456"}`} {
		var e lsblkEntry
		if err := json.Unmarshal([]byte(raw), &e); err != nil || e.FSUsed != "123" || e.FSSize != "456" {
			t.Fatalf("decode %s: %+v %v", raw, e, err)
		}
	}
}

func TestRejectInvalidThinArguments(t *testing.T) {
	if _, err := CreateThinPool("vg", "--bad", "1G"); err == nil { t.Fatal("accepted invalid name") }
	if _, err := CreateThinLV("vg", "pool", "lv", "-1G"); err == nil { t.Fatal("accepted invalid size") }
}

func TestReadOnlyCommand(t *testing.T) {
	t.Setenv("LVMTUI_READ_ONLY", "1")
	if _, err := runLVMCmd("true"); err == nil { t.Fatal("read-only command allowed") }
}
