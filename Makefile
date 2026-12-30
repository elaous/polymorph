SHELL := bash
.SHELLFLAGS := -eu -o pipefail -c

.PHONY: vscode-package
vscode-package:
	cd editors/vscode && npx --yes @vscode/vsce package
