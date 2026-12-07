# 门禁入口：合并前必须通过。
# check      —— 本地/CI 统一的完整门禁（Go 单测与契约、规约校验、前端构建、骨架容器）
# check-fast —— 跳过骨架容器的快速门禁，用于提交前自检（CI 仍跑 check）
# check-security —— 依赖与密钥扫描、安全反例
SHELL := /bin/sh
NPM ?= npm

.PHONY: check check-fast check-security spec

check:
	$(NPM) run check

check-fast:
	$(NPM) run check -- --unit-only

check-security:
	$(NPM) run security:go
	$(NPM) run security:test

spec:
	$(NPM) run spec:validate

deploy:
	node scripts/deploy.mjs
