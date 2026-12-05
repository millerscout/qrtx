// Command qrtx-tracker-kaneo is the qrtx tracker plugin for Kaneo projects.
// qrtx runs it as `qrtx-tracker-kaneo <op>` with one sdd.adapter/v1 request
// on stdin. See docs/providers.md.
package main

import (
	"github.com/millerscout/qrtx/providers/kaneo"
	"github.com/millerscout/qrtx/providers/kit"
)

func main() { kit.Main(kit.Tracker(&kaneo.Provider{})) }
