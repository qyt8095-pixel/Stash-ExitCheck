package main

import (
	"context"
	"errors"
	"net"
	"os/exec"
)

func prepare(c *exec.Cmd)       {}
func attach(c *exec.Cmd) func() { return func() {} }
func pipeDial(ctx context.Context, _, _ string) (net.Conn, error) {
	return nil, errors.New("Windows only")
}
