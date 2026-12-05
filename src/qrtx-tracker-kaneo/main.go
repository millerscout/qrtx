// Command qrtx-tracker-kaneo is the qrtx tracker plugin for Kaneo projects.
// qrtx runs it as `qrtx-tracker-kaneo <op>` with one sdd.adapter/v1 request
// on stdin. See docs/providers.md.
package main

import (
	"github.com/millerscout/qrtx/src/qrtx-kit"
	"github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider"
)

func main() { kit.Main(kit.Tracker(&kaneo.Provider{})) }
