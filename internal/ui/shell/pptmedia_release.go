//go:build !tango_dev

package shell

import "gooffice/internal/core/pptmedia"

func pptMediaBundle() (pptmedia.Bundle, error) { return pptmedia.Installed() }
