package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/11ximi/lite-clip/internal/app"
)

func main() {
	outPath := filepath.Join("assets", "LiteClip.ico")
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile(outPath, app.RenderWindowsICO(), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Generated", outPath)
}
