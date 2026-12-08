package ui

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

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

// Build the real widgets without calling Run, which queries the host's LVM.
func newNavigationTestApp(t *testing.T, vgs []model.VolumeGroup) *App {
	t.Helper()
	a := New()
	a.vgs = vgs
	root := a.buildLayout()
	a.pages = tview.NewPages().AddPage("main", root, true, true)
	a.app.SetRoot(a.pages, true).SetInputCapture(a.globalKeys).SetFocus(a.vgTable)
	return a
}

func TestPanelNavigation(t *testing.T) {
	a := newNavigationTestApp(t, nil)
	assertFocus := func(want tview.Primitive, label string) {
		t.Helper()
		if got := a.app.GetFocus(); got != want {
			t.Fatalf("focus = %T (%p), want %T (%p)", got, got, want, want)
		}
		if !strings.Contains(a.footerView.GetText(true), "Focus: "+label) {
			t.Errorf("footer does not identify focused panel %q", label)
		}
	}
	press := func(key tcell.Key, mod tcell.ModMask) {
		t.Helper()
		if got := a.globalKeys(tcell.NewEventKey(key, 0, mod)); got != nil {
			t.Fatalf("focus key %v was not consumed", key)
		}
	}
	assertFocus(a.vgTable, "Volume Groups")
	for _, next := range []struct {
		widget tview.Primitive
		label  string
	}{
		{a.pvTable, "Physical Volumes"},
		{a.lvTable, "Logical Volumes"},
		{a.jobsView, "Jobs"},
		{a.logsView, "Logs"},
		{a.navList, "Navigation"},
		{a.vgTable, "Volume Groups"},
	} {
		press(tcell.KeyTab, tcell.ModNone)
		assertFocus(next.widget, next.label)
	}
	for _, previous := range []struct {
		widget tview.Primitive
		label  string
	}{
		{a.navList, "Navigation"},
		{a.logsView, "Logs"},
		{a.jobsView, "Jobs"},
		{a.lvTable, "Logical Volumes"},
		{a.pvTable, "Physical Volumes"},
		{a.vgTable, "Volume Groups"},
	} {
		press(tcell.KeyBacktab, tcell.ModShift)
		assertFocus(previous.widget, previous.label)
	}

	// Mouse focus can change independently of the keyboard cycle.
	a.app.SetFocus(a.lvTable)
	press(tcell.KeyTab, tcell.ModNone)
	assertFocus(a.jobsView, "Jobs")
	// Some terminals report Shift+Tab as Tab with a Shift modifier.
	press(tcell.KeyTab, tcell.ModShift)
	assertFocus(a.lvTable, "Logical Volumes")

	// A read-only widget is outside the cycle; Tab must recover gracefully.
	a.app.SetFocus(a.summaryView)
	press(tcell.KeyTab, tcell.ModNone)
	assertFocus(a.navList, "Navigation")
	a.app.SetFocus(a.summaryView)
	press(tcell.KeyBacktab, tcell.ModShift)
	assertFocus(a.logsView, "Logs")
}

func TestPanelNavigationPreservesArrowKeys(t *testing.T) {
	a := newNavigationTestApp(t, []model.VolumeGroup{
		{Name: "vg_test", LVs: []model.LogicalVolume{{Name: "first"}, {Name: "second"}}},
	})
	a.app.SetFocus(a.lvTable)
	key := tcell.NewEventKey(tcell.KeyDown, 0, tcell.ModNone)
	if got := a.globalKeys(key); got != key {
		t.Fatal("arrow key should be passed through to the focused widget")
	}
	a.pages.InputHandler()(key, func(p tview.Primitive) { a.app.SetFocus(p) })
	if lv, ok := a.currentLV(); !ok || lv.Name != "second" {
		t.Fatalf("arrow key selected %v, want the second logical volume", lv)
	}
}

func TestPanelNavigationDoesNotInterceptModalKeys(t *testing.T) {
	a := newNavigationTestApp(t, nil)
	a.app.SetFocus(a.lvTable)
	form := tview.NewForm().AddInputField("Name", "", 10, nil, nil).AddInputField("Size", "", 10, nil, nil)
	a.showModal(form, 30, 7)
	for _, key := range []*tcell.EventKey{
		tcell.NewEventKey(tcell.KeyTab, 0, tcell.ModNone),
		tcell.NewEventKey(tcell.KeyBacktab, 0, tcell.ModShift),
		tcell.NewEventKey(tcell.KeyRune, 'n', tcell.ModNone),
	} {
		if got := a.globalKeys(key); got != key {
			t.Fatalf("modal input %v should be passed through unchanged", key.Key())
		}
	}
	// Deliver Tab to the real form to verify that fields can still be traversed.
	tab := tcell.NewEventKey(tcell.KeyTab, 0, tcell.ModNone)
	a.pages.InputHandler()(a.globalKeys(tab), func(p tview.Primitive) { a.app.SetFocus(p) })
	if item, _ := form.GetFocusedItemIndex(); item != 1 {
		t.Errorf("Tab focused form item %d, want the second input field", item)
	}
	if name, _ := a.pages.GetFrontPage(); name != "modal" {
		t.Fatalf("front page = %q, want modal", name)
	}
	a.closeModal()
	if got := a.app.GetFocus(); got != a.lvTable {
		t.Errorf("closing the modal restored %T, want logical volumes", got)
	}
	// Help and confirmation dialogs use the same return-focus path.
	a.showHelp()
	a.closeModal()
	if got := a.app.GetFocus(); got != a.lvTable {
		t.Error("closing help should restore the previously focused panel")
	}
}
