//go:build tango_dev

package shell

// OpenCapturePDFTools supplies real file inputs to the tools scene before a
// background MCP screenshot, without opening the native file chooser.
func (s *Shell) OpenCapturePDFTools(paths []string) {
	s.openPDFTools("merge")
	s.addPDFToolFiles(paths)
}
