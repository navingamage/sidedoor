//go:build !windows

package chrome

import (
	"os"
	"os/exec"
)

// handOver gives Chrome its ends of the pipes, as descriptors 3 and 4.
func handOver(cmd *exec.Cmd, in, out *os.File) error {
	cmd.ExtraFiles = []*os.File{in, out}
	return nil
}
