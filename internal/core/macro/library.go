package macro

import (
	"encoding/xml"
	"errors"
	"strings"
)

type Script struct {
	Name   string `xml:"name,attr"`
	Source string `xml:",chardata"`
}

type library struct {
	XMLName xml.Name `xml:"urn:onepage-office:macros:1 macros"`
	Scripts []Script `xml:"script"`
}

const maxLibraryBytes = 4 << 20

func EncodeScripts(scripts []Script) ([]byte, error) {
	if len(scripts) == 0 {
		return nil, nil
	}
	if err := validateScripts(scripts); err != nil {
		return nil, err
	}
	data, err := xml.Marshal(library{Scripts: scripts})
	if len(data) > maxLibraryBytes {
		return nil, errors.New("macro library is too large")
	}
	return data, err
}

func DecodeScripts(data []byte) ([]Script, error) {
	if len(data) == 0 {
		return nil, nil
	}
	if len(data) > maxLibraryBytes {
		return nil, errors.New("macro library is too large")
	}
	var lib library
	if err := xml.Unmarshal(data, &lib); err != nil {
		return nil, err
	}
	if err := validateScripts(lib.Scripts); err != nil {
		return nil, err
	}
	return lib.Scripts, nil
}

func validateScripts(scripts []Script) error {
	if len(scripts) > 256 {
		return errors.New("too many macros")
	}
	names := make(map[string]bool, len(scripts))
	for _, script := range scripts {
		name := strings.ToLower(strings.TrimSpace(script.Name))
		if name == "" || len(name) > 256 || len(script.Source) > MaxSourceBytes {
			return errors.New("invalid macro name or source")
		}
		if names[name] {
			return errors.New("duplicate macro name")
		}
		names[name] = true
	}
	return nil
}
