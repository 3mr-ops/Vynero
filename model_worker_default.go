//go:build !windows || !amd64 || !vynero_signed_release

package main

func runModelWorkerIfRequested(_ []string) {}
