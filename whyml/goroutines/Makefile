export WHY3CONFIG := $(or $(WHY3CONFIG),$(CURDIR)/.why3.conf)
-include .local.mk
PYTHON ?= python3
TIMEOUT ?= 5
PROVERS ?= auto
export TIMEOUT PROVERS
.PHONY: verify test negative-tests check report detect

verify test negative-tests check report:
	$(PYTHON) scripts/check.py $@

detect:
	why3 config -C .why3.conf detect
	why3 config -C .why3.conf list-provers
