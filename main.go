package main

import (
	"github.com/Wailscord/app/sdk"
	"github.com/Wailscord/debug-extension/debug"
)

func main() { sdk.Run(debug.Start) }
