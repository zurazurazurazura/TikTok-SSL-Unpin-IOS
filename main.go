package main

import (
	"os"

	"tiktokssl/patcher"
)

func main() {
	patcher.Run(os.Args)
}
