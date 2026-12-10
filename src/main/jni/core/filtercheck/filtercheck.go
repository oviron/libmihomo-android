// Package filtercheck tells whether a proxy-group or provider filter compiles
// the way the core compiles it, so a front end can refuse a filter before a
// config with it reaches the core, which panics on one that does not.
package filtercheck

import (
	"fmt"
	"strings"

	"github.com/dlclark/regexp2"
)

// Check compiles each part of filter as the core does: split by a backtick,
// each part a regexp2 pattern with no options (adapter/outboundgroup and
// adapter/provider). It returns "" for a filter the core takes, else why not,
// naming the part when there are several.
func Check(filter string) string {
	parts := strings.Split(filter, "`")
	for i, part := range parts {
		if _, err := regexp2.Compile(part, regexp2.None); err != nil {
			if len(parts) == 1 {
				return err.Error()
			}
			return fmt.Sprintf("part %d: %v", i+1, err)
		}
	}
	return ""
}
