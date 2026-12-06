// Command qrtx-tracker-planka is the qrtx tracker plugin for Planka v2
// boards. qrtx runs it as `qrtx-tracker-planka <op>` with one sdd.adapter/v1
// request on stdin. See docs/providers.md.
package main

import (
	"github.com/millerscout/qrtx/src/qrtx-kit"
	"github.com/millerscout/qrtx/src/qrtx-tracker-planka/provider"
)

func main() { kit.Main(kit.Tracker(&planka.Provider{})) }
