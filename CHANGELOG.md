## [1.2.4](https://github.com/alilotfi23/LVM-Manager-TUI/compare/v1.2.3...v1.2.4) (2026-12-16)


### Bug Fixes

* synchronize navigation and volume metadata ([0b3a032](https://github.com/alilotfi23/LVM-Manager-TUI/commit/0b3a032bbad5f578314f15146b7d5c535c0caa92))

## [1.2.3](https://github.com/alilotfi23/LVM-Manager-TUI/compare/v1.2.2...v1.2.3) (2026-12-16)


### Bug Fixes

* preserve volume selection when switching panels ([5c67f5f](https://github.com/alilotfi23/LVM-Manager-TUI/commit/5c67f5f71ee74e7bb63e88a4d366da26ef658650))

## [1.2.2](https://github.com/alilotfi23/LVM-Manager-TUI/compare/v1.2.1...v1.2.2) (2026-12-16)


### Bug Fixes

* avoid application lock reentry during screen rendering ([aa598c0](https://github.com/alilotfi23/LVM-Manager-TUI/commit/aa598c0c3dc6cdbd8c687bc0b9391148b13193ce))

## [1.2.1](https://github.com/alilotfi23/LVM-Manager-TUI/compare/v1.2.0...v1.2.1) (2026-12-16)


### Bug Fixes

* stabilize focus rendering and refine contextual storage details ([7ba9180](https://github.com/alilotfi23/LVM-Manager-TUI/commit/7ba918096504669ca6ae0051faa7ba478b65c9c5))

# [1.2.0](https://github.com/alilotfi23/LVM-Manager-TUI/compare/v1.1.0...v1.2.0) (2026-12-16)


### Bug Fixes

* deduplicate segmented logical volumes by UUID ([9fca6cc](https://github.com/alilotfi23/LVM-Manager-TUI/commit/9fca6cc1f6f56e8d6963619cb562a2c3d544839f))
* label binary capacity units accurately ([16e6fc2](https://github.com/alilotfi23/LVM-Manager-TUI/commit/16e6fc20ba4ebc02a52a142b07a95c7fe97dba43))
* label binary capacity units accurately ([81d2bb7](https://github.com/alilotfi23/LVM-Manager-TUI/commit/81d2bb744f67f10aa191418e56fb4c978ca8f782))


### Features

* highlight focused panels and show contextual actions ([7045dfe](https://github.com/alilotfi23/LVM-Manager-TUI/commit/7045dfe0d7c218c7ce5cd914d85f4d0ca84fe150))

# [1.1.0](https://github.com/alilotfi23/LVM-Manager-TUI/compare/v1.0.0...v1.1.0) (2026-12-16)


### Bug Fixes

* handle numeric and nullable filesystem statistics ([b19d5e5](https://github.com/alilotfi23/LVM-Manager-TUI/commit/b19d5e53edf0c9b154a438c4ca83adb3ba95e19f))
* report real LVM attributes and thin volume metadata ([d6af63f](https://github.com/alilotfi23/LVM-Manager-TUI/commit/d6af63f8d43486e26c0082306c7845d16408d412))
* report real LVM attributes and thin volume metadata ([109d02e](https://github.com/alilotfi23/LVM-Manager-TUI/commit/109d02e3da6213a17dece373dbac81e74b515e1e))
* report real LVM attributes and thin volume metadata ([c74036e](https://github.com/alilotfi23/LVM-Manager-TUI/commit/c74036ecda25b25bcd1a717fe3a85d00796ad074))


### Features

* add storage forms and serialize privileged operations ([c4195bb](https://github.com/alilotfi23/LVM-Manager-TUI/commit/c4195bb2660fd014cd7f97dfcb7f0e6831454fa6))
* add thin pool and thin volume commands ([d0c4b88](https://github.com/alilotfi23/LVM-Manager-TUI/commit/d0c4b88bbab7497bc6de9fe44539a567ebfe34aa))
* connect navigation and reactive volume details ([0855f1e](https://github.com/alilotfi23/LVM-Manager-TUI/commit/0855f1e0a83339f9ed77911e0897c6ab20d5b3bf))
* expose thin provisioning forms and guard removals ([a9c60d0](https://github.com/alilotfi23/LVM-Manager-TUI/commit/a9c60d0e4161ca270f826b4837b8af4dfd528c68))
* implement guarded PV and VG operations and pool expansion ([b286624](https://github.com/alilotfi23/LVM-Manager-TUI/commit/b286624cbe88d21af36039ab4c0b069a735562e2))

# 1.0.0 (2026-12-08)


### Bug Fixes

* **ci:** publish Linux package and restore release permissions ([4dc36a0](https://github.com/alilotfi23/LVM-Manager-TUI/commit/4dc36a06ee9c6ae766be26fb3a7b66a3a5a6db2e))
* correct .gitignore to not ignore cmd directory ([9c9627c](https://github.com/alilotfi23/LVM-Manager-TUI/commit/9c9627c682edc2f70a708d801684f423d93cade5))
* **ui:** restore Tab and Shift+Tab panel navigation ([3a381d2](https://github.com/alilotfi23/LVM-Manager-TUI/commit/3a381d261575b5444db9572704e8da1d28480d57))


### Features

* **cmd:** add main entrypoint for lvmtui ([b5a0baa](https://github.com/alilotfi23/LVM-Manager-TUI/commit/b5a0baacdd7f6042941e5b7a1fdc0d033455001a))
* **lvm:** implement LVM data loading and parsing ([cc0f73b](https://github.com/alilotfi23/LVM-Manager-TUI/commit/cc0f73bf8a0cab1b2014a1854c64a4b653a07b85))
* **lvm:** implement LVM mutating actions ([0d8b161](https://github.com/alilotfi23/LVM-Manager-TUI/commit/0d8b161e6d2be70f968b6da6dc7f4dabad9934f3))
* **model:** implement core data types and utility functions ([72f07d1](https://github.com/alilotfi23/LVM-Manager-TUI/commit/72f07d15ce712fbf3f3d5f8c65603af5d433996d))
* **ui:** implement terminal UI with tview ([ae8eaab](https://github.com/alilotfi23/LVM-Manager-TUI/commit/ae8eaab846b29a449449b4247083706c6fc84a07))
