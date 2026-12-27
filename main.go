// Command ios-location-mygo launches the native macOS app.
package main

import (
	_ "embed"
	"encoding/json"
	"log"

	"github.com/yeshan333/ios-location-mygo/internal/desktop"
)

// Read the same identity used by the MyGo packager when running from source.
//
//go:embed mygo.json
var appConfig []byte

func main() {
	var cfg struct{ Name, Version string }
	if err := json.Unmarshal(appConfig, &cfg); err != nil {
		log.Fatal(err)
	}
	if err := desktop.Run(cfg.Name, cfg.Version); err != nil {
		log.Fatal(err)
	}
}
