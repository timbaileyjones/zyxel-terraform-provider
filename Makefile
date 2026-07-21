.PHONY: build generate docs test fmt vet check

# Regenerates docs/ (via tfplugindocs) and formats examples/*.tf before every
# build, so docs/ can never silently drift from the provider schema.
build: generate
	go build ./...

generate:
	go generate ./...

docs: generate

test:
	go test ./...

fmt:
	gofmt -l -w .

vet:
	go vet ./...

check: fmt vet test
