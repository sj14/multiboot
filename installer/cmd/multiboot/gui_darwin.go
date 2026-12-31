//go:build gui

package main

import "os/exec"

// Keep arguments out of the AppleScript source and quote each shell word.
func privilegedCommand(args ...string) *exec.Cmd {
	const script = `on run argv
	set cmd to ""
	repeat with arg in argv
		set cmd to cmd & " " & quoted form of (contents of arg)
	end repeat
	try
		do shell script cmd with administrator privileges
	on error number -128
		error "Authorization cancelled." number 126
	end try
end run`
	return exec.Command("/usr/bin/osascript", append([]string{"-e", script}, args...)...)
}
