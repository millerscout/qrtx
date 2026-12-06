package cli

import (
	"fmt"
	"io"

	"github.com/millerscout/qrtx/src/core"
)

const autoUsage = `Usage: %[1]s auto notify|on|off|status

auto sets how qrtx keeps itself current. notify (the default) looks for a newer
release once a day in the background and prints one line when there is one.
on also installs a newer qrtx in the background and then updates the installed
plugins. off stops the check, the notice and every background install of qrtx.
on and off also set the plugin auto-update flag; notify leaves it as it is.
status shows both. QRTX_NO_UPDATE_CHECK=1 stops the check for one environment.
`

func runAuto(args []string, stdout, stderr io.Writer) error {
	if len(args) != 1 {
		fmt.Fprintf(stderr, autoUsage, qrtx.CLIName)
		return fmt.Errorf("qrtx auto: pass notify, on, off or status")
	}
	switch args[0] {
	case qrtx.AutoNotify, qrtx.AutoOn, qrtx.AutoOff:
		if err := qrtx.SetAutoMode(args[0]); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "auto-update: %s\n", args[0])
		return nil
	case "status":
		mode, plugins, err := qrtx.AutoStatus()
		if err != nil {
			return err
		}
		state := "off"
		if plugins {
			state = "on"
		}
		fmt.Fprintf(stdout, "core auto-update: %s\nplugin auto-update: %s\n", mode, state)
		return nil
	}
	return fmt.Errorf("qrtx auto: pass notify, on, off or status")
}
