package main

import (
	"os"
	"os/exec"
)

func main() {
	cmd := exec.Command("go", "run", "./cmd/server")
	cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
	_ = cmd.Run()
}
