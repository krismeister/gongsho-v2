//go:build !wasip1

// Command fault-guest is a wasip1-only test guest. Native builds are a stub.
package main

func main() { println("fault-guest runs on wasip1 only") }
