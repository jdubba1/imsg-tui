.PHONY: build install run clean

build:
	CGO_ENABLED=1 go build -o imsg-tui .

install: build
	cp imsg-tui /usr/local/bin/msg

run: build
	./imsg-tui

clean:
	rm -f imsg-tui
