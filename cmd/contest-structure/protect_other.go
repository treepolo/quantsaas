//go:build !windows

package main

func protect() func() { panic("本機反查工具需要 Windows Job 記憶體限制") }
