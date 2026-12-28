### Fixed

- The repair qrtx runs by itself at a session start no longer writes older skills over newer ones. When `.qrtx-skills.json` says a newer qrtx wrote the skills, an older `qrtx` on your `PATH` leaves the skills, the stamp and the builder agent alone and says so once a day. Explicit `qrtx install`, `qrtx update` and `qrtx skills refresh` still write what you ask.
