// Package ui builds and runs the LVM Manager terminal UI: layout, panels,
// forms/modals, and key bindings. It reads/mutates real system state through
// the lvm package and displays it using the model package's types.
package ui

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"lvmtui/internal/lvm"
	"lvmtui/internal/model"
)

const (
	colorAccent = "[#5fd7ff]"
	colorGreen  = "[#5fff87]"
	colorYellow = "[#ffd75f]"
	colorRed    = "[#ff5f5f]"
	colorMuted  = "[#6c7686]"
	colorReset  = "[-]"
	colorWhite  = "[#e6e6e6]"
	borderColor = tcell.ColorDarkSlateGray
)

// App owns the tview application, all widget references, and the in-memory
// view of LVM state (repopulated from real system state via lvm.LoadVolumeGroups).
type App struct {
	app   *tview.Application
	pages *tview.Pages

	vgs   []model.VolumeGroup
	jobs  []model.Job
	logs  []model.LogEntry
	vgIdx int
	lvIdx int

	loadErr error
	busy bool
	readOnly bool

	vgTable          *tview.Table
	detailsView      *tview.TextView
	detailsFrame     *tview.Flex
	pvTable          *tview.Table
	lvTable          *tview.Table
	navList          *tview.List
	statusView       *tview.TextView
	summaryView      *tview.TextView
	jobsView         *tview.List
	logsView         *tview.TextView
	metaView         *tview.TextView
	headerView       *tview.TextView
	footerView       *tview.TextView
	modalReturnFocus tview.Primitive
	frames map[tview.Primitive]*tview.Flex
	actionsView *tview.TextView
}

// New creates an App ready to Run.
func New() *App {
	return &App{app: tview.NewApplication(), readOnly: os.Getenv("LVMTUI_READ_ONLY") == "1"}
}

// Run loads real LVM state, builds the layout, and starts the event loop.
// It blocks until the user quits (or an unrecoverable tview error occurs).
func (a *App) Run() error {
	a.reload(true)

	root := a.buildLayout()
	a.pages = tview.NewPages().AddPage("main", root, true, true)

	a.app.SetInputCapture(a.globalKeys)

	initialFocus := tview.Primitive(a.vgTable)
	return a.app.SetRoot(a.pages, true).EnableMouse(true).SetFocus(initialFocus).Run()
}

// reload queries real LVM state via vgs/pvs/lvs/lsblk.
func (a *App) reload(first bool) {
	vgs, err := lvm.LoadVolumeGroups()
	a.loadErr = err
	if err == nil {
		a.vgs = vgs
		if a.vgIdx >= len(a.vgs) {
			a.vgIdx = 0
		}
		a.lvIdx = 0
		msg := fmt.Sprintf("Loaded %d volume group(s)", len(vgs))
		a.log("INFO", msg)
	} else {
		a.log("ERROR", err.Error())
	}
	if !first {
		a.refreshAllViews()
	}
}

func (a *App) log(level, msg string) {
	a.logs = append(a.logs, model.LogEntry{Time: time.Now().Format("15:04:05"), Level: level, Msg: msg})
	if len(a.logs) > 200 {
		a.logs = a.logs[len(a.logs)-200:]
	}
}

func (a *App) addJob(name string) int {
	a.jobs = append([]model.Job{{Name: name, Status: "Running", Started: time.Now().Format("15:04:05")}}, a.jobs...)
	if len(a.jobs) > 50 {
		a.jobs = a.jobs[:50]
	}
	return 0 // most recent job is always at index 0
}

func (a *App) finishJob(idx int, ok bool, output string) {
	if idx < 0 || idx >= len(a.jobs) {
		return
	}
	if ok {
		a.jobs[idx].Status = "Completed"
	} else {
		a.jobs[idx].Status = "Failed"
	}
	a.jobs[idx].Output = output
}

// runAction executes an LVM-mutating action in the background, tracks it as
// a Job, logs the result, and reloads real data afterward.
func (a *App) runAction(name string, fn func() (string, error)) {
	if a.readOnly || !lvm.IsRoot() || a.loadErr != nil || a.busy {
		a.log("ERROR", "Action blocked: read-only, insufficient privileges, stale state or another job running")
		a.reloadLogs()
		return
	}
	a.busy = true
	idx := a.addJob(name)
	a.refreshJobsView()
	go func() {
		out, err := fn()
		a.app.QueueUpdateDraw(func() {
			a.busy = false
			ok := err == nil
			a.finishJob(idx, ok, out)
			if ok {
				level := "INFO"
				m := name + " succeeded"
				if out != "" {
					m += ": " + out
				}
				a.log(level, m)
			} else {
				a.log("ERROR", name+" failed: "+err.Error())
			}
			a.reload(false)
		})
	}()
}

func (a *App) panelFrame(title string, primitive tview.Primitive) *tview.Flex {
	box := tview.NewFlex().SetDirection(tview.FlexRow)
	box.SetBorder(true).
		SetTitle(fmt.Sprintf(" %s ", title)).
		SetTitleAlign(tview.AlignLeft).
		SetBorderColor(borderColor).
		SetTitleColor(tcell.ColorSilver)
	box.AddItem(primitive, 0, 1, true)
	if a.frames == nil { a.frames = make(map[tview.Primitive]*tview.Flex) }
	a.frames[primitive] = box
	return box
}

func (a *App) buildLayout() tview.Primitive {
	root := tview.NewFlex().SetDirection(tview.FlexRow)
	root.AddItem(a.buildHeader(), 3, 0, false)
	root.AddItem(a.buildBody(), 0, 1, true)
	root.AddItem(a.buildFooter(), 2, 0, false)
	for _, panel := range a.focusPanels() {
		label := panel.label
		widget := panel.widget
		panel.widget.SetFocusFunc(func() { a.refreshFooter(label); a.highlightPanel(widget, label) })
		panel.widget.SetBlurFunc(func() {})
	}
	return root
}

// ---------- HEADER ----------

func (a *App) buildHeader() tview.Primitive {
	tv := tview.NewTextView().SetDynamicColors(true)
	tv.SetBorder(true).SetBorderColor(borderColor)
	a.headerView = tv
	a.refreshHeader()
	return tv
}

func (a *App) refreshHeader() {
	host, _ := os.Hostname()
	user := os.Getenv("USER")
	if user == "" {
		user = os.Getenv("USERNAME")
	}
	rootBadge := fmt.Sprintf("%s● Root%s", colorGreen, colorReset)
	if a.readOnly {
		rootBadge = "READ ONLY"
	} else if !lvm.IsRoot() {
		rootBadge = fmt.Sprintf("%s● Not root (read-only likely)%s", colorYellow, colorReset)
	}
	left := fmt.Sprintf("%s☰ LVM Manager%s  [::d]|[::-]  Host: [::b]%s%s", colorAccent, colorReset, host, colorReset)
	right := fmt.Sprintf("User: [::b]%s%s   %s   %s%s%s",
		user, colorReset, rootBadge, colorMuted, time.Now().Format("15:04:05"), colorReset)
	pad := 6
	a.headerView.SetText(left + fmt.Sprintf("%*s", pad, "") + right)
}

// ---------- FOOTER ----------

func (a *App) buildFooter() tview.Primitive {
	a.footerView = tview.NewTextView().SetDynamicColors(true).SetWrap(false)
	a.refreshFooter("—")
	return a.footerView
}

func (a *App) refreshFooter(focus string) {
	hints := [][2]string{
		{"Enter", "Select"}, {"r", "Refresh"},
		{"n", "New LV"}, {"e", "Extend LV"}, {"s", "Snapshot"}, {"x", "Remove LV"},
		{"X", "Remove VG"}, {"q", "Quit"},
	}
	if a.readOnly || !lvm.IsRoot() { hints = [][2]string{{"Enter", "Select"}, {"r", "Refresh"}, {"q", "Quit"}} }
	s := ""
	for i, h := range hints {
		if i > 0 {
			s += "   "
		}
		s += fmt.Sprintf("%s%s%s %s", colorGreen, h[0], colorReset, h[1])
	}
	a.footerView.SetText(fmt.Sprintf("%sFocus: %s%s   %sTab/Shift+Tab%s Switch panel   %s↑/↓%s Move   %s?%s Help\n%s",
		colorAccent, focus, colorReset, colorGreen, colorReset, colorGreen, colorReset, colorGreen, colorReset, s))
}

// ---------- BODY ----------

func (a *App) buildBody() tview.Primitive {
	body := tview.NewFlex().SetDirection(tview.FlexColumn)
	left := a.buildLeftSidebar()
	middle := a.buildMiddleColumn()
	rightMiddle := a.buildRightMiddleColumn()
	right := a.buildRightSidebar()

	body.AddItem(left, 26, 0, false)
	body.AddItem(middle, 0, 2, true)
	body.AddItem(rightMiddle, 0, 3, false)
	body.AddItem(right, 32, 0, false)

	// All widgets now exist; populate them once, in a safe order.
	a.refreshAllViews()
	return body
}

// ---------- LEFT SIDEBAR ----------

func (a *App) buildLeftSidebar() tview.Primitive {
	col := tview.NewFlex().SetDirection(tview.FlexRow)

	nav := tview.NewList().ShowSecondaryText(false)
	nav.SetMainTextColor(tcell.ColorWhite).
		SetSelectedBackgroundColor(tcell.ColorDarkCyan).
		SetSelectedTextColor(tcell.ColorWhite).
		SetHighlightFullLine(true)
	items := []string{"⌂  Dashboard", "▤  Volume Groups", "▥  Logical Volumes", "▦  Physical Volumes", "⚙  Jobs", "≡  Logs"}
	for _, it := range items {
		nav.AddItem(" "+it, "", 0, nil)
	}
	nav.SetSelectedFunc(func(index int, _, _ string, _ rune) {
		panels := []tview.Primitive{a.vgTable, a.vgTable, a.lvTable, a.pvTable, a.jobsView, a.logsView}
		if index >= 0 && index < len(panels) {
			a.app.SetFocus(panels[index])
		}
	})
	nav.SetCurrentItem(1)
	a.navList = nav
	col.AddItem(a.panelFrame("NAVIGATION", nav), 9, 0, false)

	shortcuts := tview.NewTextView().SetDynamicColors(true)
	shortcuts.SetText("[#5fd7ff]Tab[-] Next panel\n[#5fd7ff]Enter[-] Select\nP  Initialize PV\nG  Create VG\nA  Extend VG\nn  Create LV\nT  Thin pool\nt  Thin LV\ne  Extend\ns  Snapshot\nr  Refresh\n?  Help   q Quit")
	if a.readOnly || !lvm.IsRoot() { shortcuts.SetText("Tab  Next panel\nShift+Tab  Previous\nEnter  Select\n↑/↓  Move\nr  Refresh\n?  Help\nq  Quit") }
	col.AddItem(a.panelFrame("SHORTCUTS", shortcuts), 14, 0, false)

	status := tview.NewTextView().SetDynamicColors(true)
	a.statusView = status
	col.AddItem(a.panelFrame("STATUS", status), 6, 0, false)

	summary := tview.NewTextView().SetDynamicColors(true)
	a.summaryView = summary
	col.AddItem(a.panelFrame("SUMMARY", summary), 0, 1, false)

	return col
}

func (a *App) refreshStatus() {
	rootLine := fmt.Sprintf("%s[ Root ]%s", colorGreen, colorReset)
	if !lvm.IsRoot() {
		rootLine = fmt.Sprintf("%s[ Not root ]%s", colorYellow, colorReset)
	}
	loadLine := fmt.Sprintf("%s[ OK ]%s", colorGreen, colorReset)
	if a.loadErr != nil {
		loadLine = fmt.Sprintf("%s[ Error ]%s", colorRed, colorReset)
	}
	a.statusView.SetText(fmt.Sprintf(
		"Privileges    %s\nLVM Read      %s\nLast Updated  %s",
		rootLine, loadLine, time.Now().Format("15:04:05"),
	))
}

func (a *App) refreshSummary() {
	var totalSize, totalFree float64
	var lvCount, pvCount int
	for _, vg := range a.vgs {
		totalSize += vg.SizeBytes
		totalFree += vg.FreeBytes
		lvCount += len(vg.LVs)
		pvCount += len(vg.PVs)
	}
	used := totalSize - totalFree
	var usedPct, freePct float64
	if totalSize > 0 {
		usedPct = used / totalSize * 100
		freePct = totalFree / totalSize * 100
	}
	a.summaryView.SetText(fmt.Sprintf(
		"VGs           %d\nLVs           %d\nPVs           %d\n\nTotal Size\n  %s\nAllocated\n  %s\n  %.1f%%\nFree\n  %s\n  %.1f%%",
		len(a.vgs), lvCount, pvCount,
		model.HumanBytes(totalSize), model.HumanBytes(used), usedPct, model.HumanBytes(totalFree), freePct,
	))
}

// ---------- MIDDLE COLUMN: Volume Groups + Jobs ----------

func (a *App) buildMiddleColumn() tview.Primitive {
	col := tview.NewFlex().SetDirection(tview.FlexRow)

	table := tview.NewTable().SetSelectable(true, false).SetFixed(1, 0)
	table.SetSelectedStyle(tcell.StyleDefault.Background(tcell.ColorDarkCyan).Foreground(tcell.ColorWhite))
	a.vgTable = table
	table.SetSelectionChangedFunc(func(row, col int) {
		if a.detailsView == nil {
			return // widgets not fully built yet (initial construction)
		}
		if row-1 >= 0 && row-1 < len(a.vgs) {
			a.vgIdx = row - 1
			a.lvIdx = 0
			a.refreshDetails()
		}
	})
	col.AddItem(a.panelFrame("VOLUME GROUPS", table), 0, 1, true)

	jobsList := tview.NewList().ShowSecondaryText(false)
	jobsList.SetHighlightFullLine(true).SetSelectedBackgroundColor(tcell.ColorDarkSlateGray)
	a.jobsView = jobsList
	col.AddItem(a.panelFrame("JOBS", jobsList), 0, 1, false)

	return col
}

func (a *App) reloadVGTable() {
	t := a.vgTable
	t.Clear()
	headers := []string{"", "Name", "Status", "Size"}
	for c, h := range headers {
		t.SetCell(0, c, tview.NewTableCell(fmt.Sprintf("[::b]%s%s%s", colorMuted, h, colorReset)).
			SetSelectable(false).SetExpansion(1))
	}
	if a.loadErr != nil {
		t.SetCell(1, 0, tview.NewTableCell(fmt.Sprintf("%s⚠%s", colorRed, colorReset)))
		t.SetCell(1, 1, tview.NewTableCell(fmt.Sprintf("%sCould not read LVM state%s", colorRed, colorReset)).SetExpansion(3))
		return
	}
	if len(a.vgs) == 0 {
		t.SetCell(1, 1, tview.NewTableCell(fmt.Sprintf("%sNo volume groups found%s", colorMuted, colorReset)).SetExpansion(3))
		return
	}
	for i, vg := range a.vgs {
		dot, statusColor, statusIcon := colorGreen+"●"+colorReset, colorGreen, "✓"
		switch vg.Status() {
		case "Warning":
			dot, statusColor, statusIcon = colorYellow+"●"+colorReset, colorYellow, "⚠"
		case "Critical":
			dot, statusColor, statusIcon = colorRed+"●"+colorReset, colorRed, "✕"
		}
		row := i + 1
		t.SetCell(row, 0, tview.NewTableCell(dot).SetAlign(tview.AlignCenter))
		t.SetCell(row, 1, tview.NewTableCell(fmt.Sprintf("[::b]%s%s%s", colorWhite, vg.Name, colorReset)))
		t.SetCell(row, 2, tview.NewTableCell(fmt.Sprintf("%s%s %s%s", statusColor, statusIcon, vg.Status(), colorReset)))
		t.SetCell(row, 3, tview.NewTableCell(model.HumanBytes(vg.SizeBytes)))
	}
	if len(a.vgs) > 0 {
		if a.vgIdx >= len(a.vgs) {
			a.vgIdx = 0
		}
		t.Select(a.vgIdx+1, 0)
	}
}

func (a *App) refreshJobsView() {
	l := a.jobsView
	l.Clear()
	if len(a.jobs) == 0 {
		l.AddItem(fmt.Sprintf("%s(no jobs yet — actions you run will show up here)%s", colorMuted, colorReset), "", 0, nil)
		return
	}
	for _, j := range a.jobs {
		icon, color := "◐", colorAccent
		switch j.Status {
		case "Completed":
			icon, color = "✔", colorGreen
		case "Failed":
			icon, color = "✕", colorRed
		}
		l.AddItem(fmt.Sprintf("%s%s%s %-32s %s%s%s", color, icon, colorReset, j.Name, color, j.Status, colorReset), "", 0, nil)
	}
}

// ---------- RIGHT-MIDDLE COLUMN: Details + Logs ----------

func (a *App) buildRightMiddleColumn() tview.Primitive {
	col := tview.NewFlex().SetDirection(tview.FlexRow)
	detailsCol := tview.NewFlex().SetDirection(tview.FlexRow)

	info := tview.NewTextView().SetDynamicColors(true)
	a.detailsView = info
	detailsCol.AddItem(info, 12, 0, false)

	pvHeader := tview.NewTextView().SetDynamicColors(true).SetText(fmt.Sprintf("%s─ Physical Volumes ─%s", colorAccent, colorReset))
	detailsCol.AddItem(pvHeader, 1, 0, false)
	pvTable := tview.NewTable().SetSelectable(true, false)
	pvTable.SetSelectedStyle(tcell.StyleDefault.Background(tcell.ColorDarkCyan).Foreground(tcell.ColorWhite))
	a.pvTable = pvTable
	pvTable.SetSelectionChangedFunc(func(row, col int) {
		a.showPVDetails(row)
	})
	pvTable.SetSelectedFunc(func(row, col int) { a.showPVDetails(row) })
	detailsCol.AddItem(pvTable, 4, 0, false)

	lvHeader := tview.NewTextView().SetDynamicColors(true).SetText(fmt.Sprintf("%s─ Logical Volumes ─%s", colorAccent, colorReset))
	detailsCol.AddItem(lvHeader, 1, 0, false)
	lvTable := tview.NewTable().SetSelectable(true, false).SetFixed(1, 0)
	lvTable.SetSelectedStyle(tcell.StyleDefault.Background(tcell.ColorDarkCyan).Foreground(tcell.ColorWhite))
	lvTable.SetSelectionChangedFunc(func(row, col int) {
		if row-1 >= 0 {
			a.lvIdx = row - 1
			a.showLVDetails()
		}
	})
	lvTable.SetSelectedFunc(func(row, col int) { a.showLVDetails() })
	a.lvTable = lvTable
	detailsCol.AddItem(lvTable, 0, 1, false)

	a.detailsFrame = a.panelFrame("DETAILS", detailsCol)
	col.AddItem(a.detailsFrame, 0, 2, false)

	logs := tview.NewTextView().SetDynamicColors(true)
	a.logsView = logs
	col.AddItem(a.panelFrame("LOGS", logs), 0, 1, false)

	return col
}

func (a *App) reloadLogs() {
	s := ""
	for i, l := range a.logs {
		levelColor := colorAccent
		msgColor := colorWhite
		if l.Level == "WARN" {
			levelColor, msgColor = colorYellow, colorYellow
		} else if l.Level == "ERROR" {
			levelColor, msgColor = colorRed, colorRed
		}
		if i > 0 {
			s += "\n"
		}
		s += fmt.Sprintf("%s%s%s %s[%s]%s %s%s%s", colorMuted, l.Time, colorReset, levelColor, l.Level, colorReset, msgColor, l.Msg, colorReset)
	}
	a.logsView.SetText(s)
	a.logsView.ScrollToEnd()
}

func (a *App) currentVG() (*model.VolumeGroup, bool) {
	if a.vgIdx < 0 || a.vgIdx >= len(a.vgs) {
		return nil, false
	}
	return &a.vgs[a.vgIdx], true
}

func (a *App) currentLV() (*model.LogicalVolume, bool) {
	vg, ok := a.currentVG()
	if !ok || a.lvIdx < 0 || a.lvIdx >= len(vg.LVs) {
		return nil, false
	}
	return &vg.LVs[a.lvIdx], true
}

func (a *App) refreshDetails() {
	vg, ok := a.currentVG()
	if !ok {
		a.detailsFrame.SetTitle(" DETAILS ")
		a.detailsView.SetText(fmt.Sprintf("%sNo volume group selected.%s", colorMuted, colorReset))
		a.pvTable.Clear()
		a.lvTable.Clear()
		return
	}

	statusColor, statusIcon := colorGreen, "✓"
	switch vg.Status() {
	case "Warning":
		statusColor, statusIcon = colorYellow, "⚠"
	case "Critical":
		statusColor, statusIcon = colorRed, "✕"
	}

	text := fmt.Sprintf(
		"%sName%s          %s\n%sUUID%s          %s\n%sStatus%s        %s%s %s%s\n%sSize%s          %s\n%sUsed%s          %s (%.1f%%)\n%sFree%s          %s\n%sExtent Size%s   %s\n%sTotal Extents%s %d\n%sAlloc/Free%s    %d / %d\n\n%s",
		colorMuted, colorReset, vg.Name,
		colorMuted, colorReset, vg.UUID,
		colorMuted, colorReset, statusColor, statusIcon, vg.Status(), colorReset,
		colorMuted, colorReset, model.HumanBytes(vg.SizeBytes),
		colorMuted, colorReset, model.HumanBytes(vg.UsedBytes()), vg.UsedPercent(),
		colorMuted, colorReset, model.HumanBytes(vg.FreeBytes),
		colorMuted, colorReset, model.HumanBytes(vg.ExtentSize),
		colorMuted, colorReset, vg.ExtentCount,
		colorMuted, colorReset, vg.AllocCount(), vg.FreeCount,
		model.CapacityBar(vg.UsedPercent(), 40),
	)
	a.detailsView.SetText(text)
	a.detailsFrame.SetTitle(fmt.Sprintf(" DETAILS: %s ", vg.Name))

	a.pvTable.Clear()
	for i, pv := range vg.PVs {
		a.pvTable.SetCell(i, 0, tview.NewTableCell(fmt.Sprintf("%s⚡%s %s", colorAccent, colorReset, pv.Name)))
		a.pvTable.SetCell(i, 1, tview.NewTableCell(model.HumanBytes(pv.SizeBytes)))
		a.pvTable.SetCell(i, 2, tview.NewTableCell(pv.Attr))
		a.pvTable.SetCell(i, 3, tview.NewTableCell(pv.Status()))
	}
	if len(vg.PVs) == 0 {
		a.pvTable.SetCell(0, 0, tview.NewTableCell(fmt.Sprintf("%s(no physical volumes)%s", colorMuted, colorReset)))
	}

	a.lvTable.Clear()
	headers := []string{"LV Name", "Size", "Used", "FS", "Mount Point", "Attr"}
	for c, h := range headers {
		a.lvTable.SetCell(0, c, tview.NewTableCell(fmt.Sprintf("[::b]%s%s%s", colorMuted, h, colorReset)).SetSelectable(false))
	}
	for i, lv := range vg.LVs {
		row := i + 1
		usedStr := "-"
		fsStr := lv.FSType
		mountStr := lv.MountPoint
		if lv.HasFSInfo {
			usedStr = model.HumanBytes(lv.FSUsed)
		}
		if fsStr == "" {
			fsStr = "-"
		}
		if mountStr == "" {
			mountStr = "-"
		}
		a.lvTable.SetCell(row, 0, tview.NewTableCell(lv.Name))
		a.lvTable.SetCell(row, 1, tview.NewTableCell(model.HumanBytes(lv.SizeBytes)))
		a.lvTable.SetCell(row, 2, tview.NewTableCell(usedStr))
		a.lvTable.SetCell(row, 3, tview.NewTableCell(fsStr))
		a.lvTable.SetCell(row, 4, tview.NewTableCell(mountStr))
		a.lvTable.SetCell(row, 5, tview.NewTableCell(lv.Attr))
	}
	if len(vg.LVs) == 0 {
		a.lvTable.SetCell(1, 0, tview.NewTableCell(fmt.Sprintf("%s(no logical volumes)%s", colorMuted, colorReset)))
	} else if a.lvIdx < len(vg.LVs) {
		a.lvTable.Select(a.lvIdx+1, 0)
	}

	a.detailsView.SetText(text)
	a.detailsFrame.SetTitle(fmt.Sprintf(" DETAILS: %s ", vg.Name))
	a.refreshMeta()
	a.updateActions("")
	if a.app.GetFocus() == a.lvTable { a.showLVDetails() }
	if a.app.GetFocus() == a.pvTable { row, _ := a.pvTable.GetSelection(); a.showPVDetails(row) }
}

// ---------- RIGHT SIDEBAR: Actions + Metadata ----------

func (a *App) buildRightSidebar() tview.Primitive {
	col := tview.NewFlex().SetDirection(tview.FlexRow)

	actions := tview.NewTextView().SetDynamicColors(true)
	a.actionsView = actions

	col.AddItem(a.panelFrame("ACTIONS", actions), 0, 2, false)

	meta := tview.NewTextView().SetDynamicColors(true)
	a.metaView = meta
	col.AddItem(a.panelFrame("METADATA", meta), 0, 1, false)
	return col
}

func (a *App) refreshMeta() {
	vg, ok := a.currentVG()
	if !ok {
		a.metaView.SetText(fmt.Sprintf("%s(no volume group selected)%s", colorMuted, colorReset))
		return
	}
	tags := vg.Tags
	if tags == "" {
		tags = "-"
	}
	a.metaView.SetText(fmt.Sprintf(
		"%sName%s     %s\n%sUUID%s\n%s\n%sAttr%s     %s\n%sPV Count%s %d\n%sLV Count%s %d\n%sSnaps%s    %d\n%sTags%s     %s",
		colorMuted, colorReset, vg.Name,
		colorMuted, colorReset, vg.UUID,
		colorMuted, colorReset, vg.Attr,
		colorMuted, colorReset, vg.PVCount,
		colorMuted, colorReset, vg.LVCount,
		colorMuted, colorReset, vg.SnapCount,
		colorMuted, colorReset, tags,
	))
}

// ---------- REFRESH ALL ----------

func (a *App) refreshAllViews() {
	a.refreshHeader()
	a.refreshStatus()
	a.refreshSummary()
	a.reloadVGTable()
	a.refreshJobsView()
	a.refreshDetails()
	a.reloadLogs()
}

// ---------- GLOBAL KEYS ----------

// A focusable panel can update the footer when focus changes, including via mouse.
type focusPanel struct {
	label  string
	widget interface {
		tview.Primitive
		SetFocusFunc(func()) *tview.Box
		SetBlurFunc(func()) *tview.Box
	}
}

func (a *App) focusPanels() []focusPanel {
	return []focusPanel{
		{"Navigation", a.navList},
		{"Volume Groups", a.vgTable},
		{"Physical Volumes", a.pvTable},
		{"Logical Volumes", a.lvTable},
		{"Jobs", a.jobsView},
		{"Logs", a.logsView},
	}
}

// cycleFocus uses the actual tview focus so mouse selection and keyboard
// navigation remain in sync. The cycle wraps in either direction.
func (a *App) cycleFocus(reverse bool) {
	panels := a.focusPanels()
	current := a.app.GetFocus()
	for i, panel := range panels {
		if panel.widget == current {
			next := (i + 1) % len(panels)
			if reverse {
				next = (i - 1 + len(panels)) % len(panels)
			}
			a.app.SetFocus(panels[next].widget)
			return
		}
	}
	// A click on a read-only panel can put focus outside the cycle.
	if reverse {
		a.app.SetFocus(panels[len(panels)-1].widget)
	} else {
		a.app.SetFocus(panels[0].widget)
	}
}

func (a *App) globalKeys(event *tcell.EventKey) *tcell.EventKey {
	// Let modals (forms) handle their own input; only intercept on the main page.
	if name, _ := a.pages.GetFrontPage(); name != "main" {
		return event
	}
	switch event.Key() {
	case tcell.KeyTab:
		a.cycleFocus(event.Modifiers()&tcell.ModShift != 0)
		return nil
	case tcell.KeyBacktab:
		a.cycleFocus(true)
		return nil
	}
	if (a.readOnly || !lvm.IsRoot()) && strings.ContainsRune("PGAtTnesxXc", event.Rune()) { return nil }
	switch event.Rune() {
	case 'q':
		if a.busy { return nil }
		a.app.Stop()
		return nil
	case 'r':
		if !a.busy { a.reload(false) }
		return nil
	case '?':
		a.showHelp()
		return nil
	case 'P':
		a.showStorageForm("pv")
		return nil
	case 'G':
		a.showStorageForm("vg")
		return nil
	case 'A':
		a.showStorageForm("extend")
		return nil
	case 't':
		a.showThinForm(false)
		return nil
	case 'T':
		a.showThinForm(true)
		return nil
	case 'n':
		a.showCreateLVForm()
		return nil
	case 'e':
		a.showExtendLVForm()
		return nil
	case 's':
		a.showSnapshotForm()
		return nil
	case 'x':
		a.showRemoveLVConfirm()
		return nil
	case 'X':
		a.showRemoveVGConfirm()
		return nil
	case 'c':
		a.doCheckVG()
		return nil
	}
	return event
}

func (a *App) doCheckVG() {
	vg, ok := a.currentVG()
	if !ok {
		return
	}
	a.runAction("vgck "+vg.Name, func() (string, error) {
		return lvm.CheckVG(vg.Name)
	})
}

// ---------- MODALS ----------

func (a *App) openModal(page, focus tview.Primitive) {
	a.modalReturnFocus = a.app.GetFocus()
	a.pages.AddPage("modal", page, true, true)
	a.app.SetFocus(focus)
}

func (a *App) closeModal() {
	a.pages.RemovePage("modal")
	focus := a.modalReturnFocus
	if focus == nil {
		focus = a.vgTable
	}
	a.modalReturnFocus = nil
	a.app.SetFocus(focus)
}

func (a *App) showModal(p tview.Primitive, width, height int) {
	modal := tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(tview.NewFlex().SetDirection(tview.FlexRow).
			AddItem(nil, 0, 1, false).
			AddItem(p, height, 0, true).
			AddItem(nil, 0, 1, false), width, 0, true).
		AddItem(nil, 0, 1, false)
	a.openModal(modal, p)
}

func (a *App) showHelp() {
	modal := tview.NewModal().
		SetText("LVM Manager TUI\n\nn: Create LV   e: Extend LV   s: Snapshot LV\nT: Create thin pool   t: Create thin LV\nP: Initialize PV   G: Create VG   A: Extend VG\nx: Remove LV   X: Remove VG   c: Check VG\nr: Refresh (re-reads real vgs/pvs/lvs)   q: Quit\n\n↑/↓ move within a panel. Tab switches focus to the next panel;\nShift+Tab switches to the previous panel.\n\nActions run real lvm2 commands and require root.").
		AddButtons([]string{"Close"}).
		SetDoneFunc(func(i int, l string) { a.closeModal() })
	a.openModal(modal, modal)
}

func (a *App) showConfirm(text string, onConfirm func()) {
	modal := tview.NewModal().
		SetText(text).
		AddButtons([]string{"Cancel", "Confirm"}).
		SetDoneFunc(func(i int, label string) {
			a.closeModal()
			if label == "Confirm" {
				onConfirm()
			}
		})
	a.openModal(modal, modal)
}

func (a *App) showCreateLVForm() {
	vg, ok := a.currentVG()
	if !ok {
		return
	}
	name, size := "", "1G"
	form := tview.NewForm()
	form.AddInputField("LV name", "", 24, nil, func(t string) { name = t })
	form.AddInputField("Size (e.g. 10G, 500M)", size, 24, nil, func(t string) { size = t })
	form.AddButton("Create", func() {
		a.closeModal()
		if name == "" || size == "" {
			a.log("ERROR", "Create LV cancelled: name and size are required")
			return
		}
		a.runAction(fmt.Sprintf("lvcreate -n %s -L %s %s", name, size, vg.Name), func() (string, error) {
			return lvm.CreateLV(vg.Name, name, size)
		})
	})
	form.AddButton("Cancel", func() { a.closeModal() })
	form.SetBorder(true).SetTitle(fmt.Sprintf(" Create Logical Volume in %s ", vg.Name)).SetTitleAlign(tview.AlignLeft)
	a.showModal(form, 60, 9)
}

func (a *App) showExtendLVForm() {
	lv, ok := a.currentLV()
	if !ok {
		a.log("ERROR", "Extend LV: no logical volume selected")
		return
	}
	size := "1G"
	form := tview.NewForm()
	form.AddInputField(fmt.Sprintf("Grow %s by (e.g. 10G)", lv.Name), size, 24, nil, func(t string) { size = t })
	form.AddButton("Extend", func() {
		a.closeModal()
		if size == "" {
			return
		}
		a.runAction(fmt.Sprintf("lvextend -r -L +%s %s", size, lv.Path), func() (string, error) {
			if lv.SegmentType == "thin-pool" { return lvm.ExtendPool(lv.VGName, lv.Name, size) }
			return lvm.ExtendLV(lv.Path, size)
		})
	})
	form.AddButton("Cancel", func() { a.closeModal() })
	form.SetBorder(true).SetTitle(fmt.Sprintf(" Extend %s ", lv.Name)).SetTitleAlign(tview.AlignLeft)
	a.showModal(form, 60, 7)
}

func (a *App) showSnapshotForm() {
	lv, ok := a.currentLV()
	if !ok {
		a.log("ERROR", "Snapshot LV: no logical volume selected")
		return
	}
	name, size := lv.Name+"_snap", "1G"
	form := tview.NewForm()
	form.AddInputField("Snapshot name", name, 24, nil, func(t string) { name = t })
	form.AddInputField("Snapshot size (e.g. 5G)", size, 24, nil, func(t string) { size = t })
	form.AddButton("Create Snapshot", func() {
		a.closeModal()
		if name == "" || size == "" {
			return
		}
		a.runAction(fmt.Sprintf("lvcreate -s -n %s -L %s %s", name, size, lv.Path), func() (string, error) {
			if lv.SegmentType == "thin" { return lvm.SnapshotThinLV(lv.Path, name) }
			return lvm.SnapshotLV(lv.Path, name, size)
		})
	})
	form.AddButton("Cancel", func() { a.closeModal() })
	form.SetBorder(true).SetTitle(fmt.Sprintf(" Snapshot %s ", lv.Name)).SetTitleAlign(tview.AlignLeft)
	a.showModal(form, 60, 9)
}

func (a *App) showRemoveLVConfirm() {
	lv, ok := a.currentLV()
	if !ok {
		a.log("ERROR", "Remove LV: no logical volume selected")
		return
	}
	if lv.MountPoint != "" || lv.Path == "" || lv.SegmentType == "thin-pool" { a.log("ERROR", "Refusing removal of mounted, unavailable or pool volume"); return }
	a.showConfirm(fmt.Sprintf("Remove logical volume %s (%s)?\nThis destroys all data on it and cannot be undone.", lv.Name, lv.Path), func() {
		a.runAction("lvremove "+lv.Path, func() (string, error) {
			return lvm.RemoveLV(lv.Path)
		})
	})
}

func (a *App) showRemoveVGConfirm() {
	vg, ok := a.currentVG()
	if !ok {
		return
	}
	if len(vg.LVs) != 0 { a.log("ERROR", "Remove VG requires an empty volume group"); return }
	a.showConfirm(fmt.Sprintf("Remove volume group %s?\nThis removes ALL logical volumes in it and cannot be undone.", vg.Name), func() {
		a.runAction("vgremove "+vg.Name, func() (string, error) {
			return lvm.RemoveVG(vg.Name)
		})
	})
}

func (a *App) showLVDetails() {
	lv, ok := a.currentLV()
	if !ok || a.metaView == nil { return }
	a.detailsFrame.SetTitle(" DETAILS: " + tview.Escape(lv.Name) + " ")
	a.updateActions("Logical Volumes")
	field := func(label, value string) string { if value == "" { value = "—" }; return colorMuted + fmt.Sprintf("%-15s", label) + colorReset + "  " + tview.Escape(value) }
	lines := []string{field("Volume", lv.Name), field("VG", lv.VGName), field("Capacity", model.HumanBytes(lv.SizeBytes)), field("Filesystem", lv.FSType), field("Mount", lv.MountPoint), field("Path", lv.Path)}
	if lv.FSType == "swap" { lines = append(lines, field("Usage", "Swap space (not filesystem usage)")) } else if lv.HasFSInfo && lv.FSSize > 0 {
		lines = append(lines, field("FS used", model.HumanBytes(lv.FSUsed)+" / "+model.HumanBytes(lv.FSSize)), model.CapacityBar(100*lv.FSUsed/lv.FSSize, 24))
	}
	if lv.Pool != "" { lines = append(lines, field("Pool", lv.Pool)) }
	if lv.DataPercent != "" { lines = append(lines, field("Data usage", lv.DataPercent+"%")) }
	if lv.MetadataPercent != "" { lines = append(lines, field("Metadata usage", lv.MetadataPercent+"%")) }
	a.detailsView.SetText(strings.Join(lines, "\n"))
	meta := []string{colorMuted+"UUID"+colorReset+"\n"+tview.Escape(lv.UUID), field("Attr", lv.Attr), field("Type", lv.SegmentType)}
	if lv.Origin != "" { meta = append(meta, field("Origin", lv.Origin)) }
	a.metaView.SetText(strings.Join(meta, "\n"))
}

func (a *App) showPVDetails(row int) {
	vg, ok := a.currentVG()
	if !ok || row < 0 || row >= len(vg.PVs) || a.metaView == nil { return }
	pv := vg.PVs[row]
	a.detailsFrame.SetTitle(" DETAILS: " + tview.Escape(pv.Name) + " ")
	a.updateActions("Physical Volumes")
	a.detailsView.SetText(tview.Escape(fmt.Sprintf("Physical volume: %s\nVG: %s\nSize: %s\nFree: %s\nStatus: %s", pv.Name, pv.VGName, model.HumanBytes(pv.SizeBytes), model.HumanBytes(pv.FreeBytes), pv.Status())))
	a.metaView.SetText(tview.Escape(fmt.Sprintf("UUID: %s\nAttr: %s", pv.UUID, pv.Attr)))
}

func (a *App) showThinForm(createPool bool) {
	vg, ok := a.currentVG()
	if !ok || !lvm.IsRoot() { a.log("ERROR", "Select a VG and run as root"); return }
	vgName := vg.Name
	name, size, pool := "", "1G", ""
	form := tview.NewForm()
	if !createPool {
		var pools []string
		for _, lv := range vg.LVs { if lv.SegmentType == "thin-pool" { pools = append(pools, lv.Name) } }
		if len(pools) == 0 { a.log("ERROR", "Create a thin pool first (T)"); return }
		pool = pools[0]
		form.AddDropDown("Thin pool", pools, 0, func(option string, _ int) { pool = option })
	}
	form.AddInputField("Name", name, 24, nil, func(v string) { name = v })
	form.AddInputField("Size (e.g. 10G)", size, 24, nil, func(v string) { size = v })
	form.AddButton("Create", func() {
		a.closeModal()
		a.runAction("Create thin storage "+name, func() (string, error) {
			if createPool { return lvm.CreateThinPool(vgName, name, size) }
			return lvm.CreateThinLV(vgName, pool, name, size)
		})
	})
	form.AddButton("Cancel", func() { a.closeModal() })
	form.SetBorder(true).SetTitle(" Thin provisioning ")
	a.showModal(form, 65, 12)
}

func (a *App) showStorageForm(kind string) {
	if a.readOnly || !lvm.IsRoot() || a.busy || a.loadErr != nil { return }
	device, name, confirm := "", "", ""
	if kind == "extend" { vg, ok := a.currentVG(); if !ok { return }; name = vg.Name }
	form := tview.NewForm()
	if kind == "vg" { form.AddInputField("VG name", name, 24, nil, func(v string) { name = v }) }
	form.AddInputField("Device (/dev/...)", "", 32, nil, func(v string) { device = v })
	form.AddInputField("Type device to confirm", "", 32, nil, func(v string) { confirm = v })
	form.AddButton("Apply", func() {
		a.closeModal()
		if device == "" || confirm != device { a.log("ERROR", "Device confirmation mismatch"); a.reloadLogs(); return }
		a.runAction("Storage "+kind+" "+device, func() (string, error) {
			switch kind { case "pv": return lvm.CreatePV(device); case "vg": return lvm.CreateVG(name, device); default: return lvm.ExtendVG(name, device) }
		})
	})
	form.AddButton("Cancel", func() { a.closeModal() })
	form.SetBorder(true).SetTitle(" Storage management: "+kind+" (verify device!) ")
	a.showModal(form, 72, 13)
}

func (a *App) clearPanelHighlights() {
	for _, frame := range a.frames { frame.SetBorderColor(borderColor).SetTitleColor(tcell.ColorSilver) }
}

func (a *App) highlightPanel(widget tview.Primitive, label string) {
	a.syncFocus(widget)
	if widget == a.lvTable { a.showLVDetails() }
	if widget == a.pvTable { row, _ := a.pvTable.GetSelection(); a.showPVDetails(row) }
	
	a.updateActions(label)
}

func (a *App) updateActions(label string) {
	if a.actionsView == nil { return }
	if a.readOnly || !lvm.IsRoot() {
		a.actionsView.SetText("[yellow]READ ONLY[-]\n\nStorage changes disabled.\n\n[#6c7686]P/G/A  PV and VG\nn/T/t  Create volumes\ne/s    Extend / snapshot\nx/X    Remove[-]\n\n[white]r  Refresh\n?  Help[-]")
		return
	}
	var actions string
	switch label {
	case "Logical Volumes":
		actions = "[#5fd7ff]LOGICAL VOLUME[-]\ne  Extend LV / pool\ns  Snapshot\n[red]x  Remove LV[-]"
	case "Physical Volumes":
		actions = "[#5fd7ff]PHYSICAL VOLUME[-]\nP  Initialize blank PV\nA  Add PV to VG"
	default:
		actions = "[#5fd7ff]STORAGE[-]\nP  Initialize PV\nG  Create VG\nA  Extend VG\nn  Create LV\nT  Create thin pool\nt  Create thin LV\nc  Check VG\n[red]X  Remove empty VG[-]"
	}
	a.actionsView.SetText(actions + "\n\n[#5fd7ff]GENERAL[-]\nr  Refresh\n?  Help")
}

func (a *App) syncFocus(focus tview.Primitive) {
	if a.pages == nil || a.footerView == nil { return }
	if name, _ := a.pages.GetFrontPage(); name != "main" { return }
	a.clearPanelHighlights()
	active := tcell.StyleDefault.Background(tcell.ColorDarkCyan).Foreground(tcell.ColorWhite)
	inactive := tcell.StyleDefault.Background(tcell.ColorDarkSlateGray).Foreground(tcell.ColorSilver)
	for _, table := range []*tview.Table{a.vgTable, a.lvTable, a.pvTable} {
		if table == nil { continue }
		style := inactive
		if focus == table { style = active }
		table.SetSelectedStyle(style)
	}
	for _, list := range []*tview.List{a.navList, a.jobsView} {
		if list == nil { continue }
		bg := tcell.ColorDarkSlateGray
		if focus == list { bg = tcell.ColorDarkCyan }
		list.SetSelectedBackgroundColor(bg).SetSelectedTextColor(tcell.ColorWhite)
	}
	for _, panel := range a.focusPanels() {
		if focus != panel.widget { continue }
		frame := a.frames[focus]
		if focus == a.lvTable || focus == a.pvTable { frame = a.detailsFrame }
		if frame != nil { frame.SetBorderColor(tcell.ColorAqua).SetTitleColor(tcell.ColorAqua) }
		if a.navList != nil && focus != a.navList {
			for i, widget := range []tview.Primitive{a.vgTable, a.lvTable, a.pvTable, a.jobsView, a.logsView} {
				if focus == widget { a.navList.SetCurrentItem(i+1); break }
			}
		}
		a.refreshFooter(panel.label)
		return
	}
}
