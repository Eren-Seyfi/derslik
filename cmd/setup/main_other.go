//go:build !windows

// Command setup is SinifKurulum.exe, the installer. It only runs on Windows.
package main

import "fmt"

func main() { fmt.Println("Kurulum yalnızca Windows'ta çalışır.") }
