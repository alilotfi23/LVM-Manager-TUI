package ui

import (
	"testing"

	"lvmtui/internal/model"
)

func TestCurrentVGAndLV(t *testing.T) {
	a := &App{
		vgs: []model.VolumeGroup{
			{Name: "vg_system", LVs: []model.LogicalVolume{{Name: "root"}, {Name: "home"}}},
			{Name: "vg_backup", LVs: []model.LogicalVolume{{Name: "backup"}}},
		},
	}

	// No selection made yet (zero value) should resolve to the first VG.
	vg, ok := a.currentVG()
	if !ok || vg.Name != "vg_system" {
		t.Fatalf("currentVG() = %v, %v; want vg_system, true", vg, ok)
	}

	a.vgIdx = 1
	vg, ok = a.currentVG()
	if !ok || vg.Name != "vg_backup" {
		t.Fatalf("currentVG() after selecting index 1 = %v, %v; want vg_backup, true", vg, ok)
	}

	// Out-of-range index should fail gracefully rather than panic/index out of range.
	a.vgIdx = 99
	if _, ok := a.currentVG(); ok {
		t.Error("currentVG() with out-of-range vgIdx should return ok=false")
	}

	// No VGs at all.
	empty := &App{}
	if _, ok := empty.currentVG(); ok {
		t.Error("currentVG() on an App with no VGs should return ok=false")
	}

	// LV selection within the current VG.
	a.vgIdx = 0
	a.lvIdx = 1
	lv, ok := a.currentLV()
	if !ok || lv.Name != "home" {
		t.Fatalf("currentLV() = %v, %v; want home, true", lv, ok)
	}

	a.lvIdx = 99
	if _, ok := a.currentLV(); ok {
		t.Error("currentLV() with out-of-range lvIdx should return ok=false")
	}
}

func TestLogBufferTrimsToLimit(t *testing.T) {
	a := &App{}
	for i := 0; i < 250; i++ {
		a.log("INFO", "line")
	}
	if len(a.logs) != 200 {
		t.Errorf("len(a.logs) = %d, want capped at 200", len(a.logs))
	}
}

func TestJobLifecycle(t *testing.T) {
	a := &App{}

	idx := a.addJob("lvcreate -n test vg_data")
	if len(a.jobs) != 1 {
		t.Fatalf("expected 1 job after addJob, got %d", len(a.jobs))
	}
	if a.jobs[idx].Status != "Running" {
		t.Errorf("new job status = %q, want Running", a.jobs[idx].Status)
	}

	a.finishJob(idx, true, "Logical volume created")
	if a.jobs[idx].Status != "Completed" {
		t.Errorf("job status after success = %q, want Completed", a.jobs[idx].Status)
	}
	if a.jobs[idx].Output != "Logical volume created" {
		t.Errorf("job output = %q, want %q", a.jobs[idx].Output, "Logical volume created")
	}

	idx2 := a.addJob("lvremove /dev/vg_data/test")
	if a.jobs[idx2].Name != "lvremove /dev/vg_data/test" {
		t.Fatalf("expected most recent job at index %d, got %+v", idx2, a.jobs[idx2])
	}
	a.finishJob(idx2, false, "Logical volume is in use")
	if a.jobs[idx2].Status != "Failed" {
		t.Errorf("job status after failure = %q, want Failed", a.jobs[idx2].Status)
	}

	// finishJob with an out-of-range index must not panic.
	a.finishJob(999, true, "should be ignored")
	a.finishJob(-1, true, "should be ignored")
}

func TestJobHistoryCapsAt50(t *testing.T) {
	a := &App{}
	for i := 0; i < 60; i++ {
		a.addJob("job")
	}
	if len(a.jobs) != 50 {
		t.Errorf("len(a.jobs) = %d, want capped at 50", len(a.jobs))
	}
}
