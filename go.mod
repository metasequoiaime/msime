// The repository's root Go module: the Go core (core/) and its commands (cmd/), design section 3.1. It sits at the repository root so //go:embed reaches shared/contracts and resources. Modules nested below it (apps/settings-nsgo, crates/engine-capi/go, the spikes) are their own modules and are excluded from it automatically; go.work joins the ones the core builds with.
module msime

go 1.27.0

// Build output and package manager trees that may hold .go files of their own, so that ./... from the root never walks them. A pattern without ./ matches a directory of that name at any depth; ignore takes no wildcards, so each package's dist is listed.
ignore (
	./packages/ui/dist
	./packages/web-engine/dist
	./target
	node_modules
)

require (
	github.com/BurntSushi/toml v1.4.0
	github.com/ebitengine/purego v0.11.3
	github.com/fsnotify/fsnotify v1.10.1
	github.com/go-json-experiment/json v1.27.2
	github.com/nationallibraryofnorway/whatwg-url v0.9.0
	github.com/rivo/uniseg v0.4.7
	golang.org/x/crypto v0.59.0
	golang.org/x/image v0.45.0
	golang.org/x/net v0.62.0
	golang.org/x/sys v0.50.0
	golang.org/x/text v0.44.0
	msime/engine-go v0.0.0
)

replace msime/engine-go => ./crates/engine-capi/go
