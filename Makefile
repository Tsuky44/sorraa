# Thin wrappers: the tasks themselves live in tools/dev so that they run the
# same way where make is not available (Windows).
.PHONY: check generate test lint build hooks

check generate test lint build hooks:
	go run ./tools/dev $@
