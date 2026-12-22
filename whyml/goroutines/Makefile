export WHY3CONFIG := $(or $(WHY3CONFIG),$(CURDIR)/.why3.conf)
-include .local.mk
TIMEOUT ?= 5
PROVERS ?= auto
export TIMEOUT PROVERS
.PHONY: verify plugin test negative-tests check report detect

verify plugin test negative-tests check report:
	go run ./cmd/check $@

detect:
	why3 config -C .why3.conf detect
	why3 config -C .why3.conf list-provers
