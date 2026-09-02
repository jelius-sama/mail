# Config Options:
BUILD_DIR ?= ./build
HOST ?= https://mail.jelius.dev
ASSET_CDN_HOST ?= https://cdn.jelius.dev
VERSION := 0.0.1
PORT ?= :5001
BIN := $(BUILD_DIR)/mail
ARCH ?= amd64

.PHONY: dev
dev:
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 GOOS=linux go build -ldflags "\
		    -s -w \
		    -X main.Environment=development  \
		    -X main.Host=$(HOST) \
		    -X main.AssetCDNHost=http://localhost$(PORT) \
		    -X main.Version=$(VERSION) \
		    -X main.Port=$(PORT)" \
		    -o $(BIN)-dev ./cmd/web
	$(BIN)-dev

$(BIN)-$(VERSION):
	@mkdir -p $(BUILD_DIR)
	tailwindcss -i ./assets/css/globals.css -o ./assets/css/output-$(VERSION).css
	templ generate
	CGO_ENABLED=0 GOOS=linux GOARCH=$(ARCH) go build -ldflags "\
		    -s -w \
		    -X main.Environment=production \
		    -X main.Host=$(HOST) \
		    -X main.AssetCDNHost=$(ASSET_CDN_HOST) \
		    -X main.Version=$(VERSION) \
		    -X main.Port=$(PORT)" \
		    -trimpath -buildvcs=false -o $(BIN)-$(VERSION) ./cmd/web

.PHONY: build
build: $(BIN)-$(VERSION)
	tar -czvf $(BIN)-$(VERSION).tar.gz \
		--transform="s|^\(\./\)\?|$(notdir $(BIN))-$(VERSION)/|" \
		./assets $(BIN)-$(VERSION)

.PHONY: clean
clean:
	rm -rf $(BUILD_DIR)
