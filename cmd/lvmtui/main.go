// Command lvmtui is a terminal UI for managing LVM (Logical Volume Manager)
// volume groups, physical volumes, and logical volumes on Linux. It reads
// and mutates real system state via vgs/pvs/lvs/lsblk and lvcreate/lvextend/
// lvremove/etc., and requires root privileges to do so. See the project
// README for details.
package main

import (
	"fmt"
	"os"

	"lvmtui/internal/ui"
)

func main() {
	if err := ui.New().Run(); err != nil {
		fmt.Fprintln(os.Stderr, "fatal:", err)
		os.Exit(1)
	}
}
