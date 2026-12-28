.PHONY: help build test cross clean arch deb rpm linux darwin windows android termux

help:
	@./build.sh --help

build:
	@./build.sh go

test:
	@./test.sh

cross:
	@./build.sh cross

linux:
	@./build.sh linux

darwin:
	@./build.sh darwin

windows:
	@./build.sh windows

clean:
	@./clean.sh

arch:
	@./build.sh arch

deb:
	@./build.sh deb

rpm:
	@./build.sh rpm

android:
	@./build.sh android

termux:
	@./build.sh termux
