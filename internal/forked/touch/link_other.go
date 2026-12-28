//go:build !linux

// Local addition, no upstream source: touch -h is refused where it cannot work.

package touch

import "fmt"

func (c *cmd) touchLink(path string) error {
	return fmt.Errorf("%s: -h is not supported on this platform", path)
}
