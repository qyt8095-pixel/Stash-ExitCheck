package main

import "os/exec"

func prepare(c *exec.Cmd)       {}
func attach(c *exec.Cmd) func() { return func() {} }
