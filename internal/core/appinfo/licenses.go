package appinfo

import (
	_ "embed"
	"encoding/csv"
	"strings"
)

//go:embed third-party-licenses.csv
var licensesCSV string

type ThirdPartyLicense struct {
	Component string
	URL       string
	Name      string
}

func ThirdPartyLicenses() ([]ThirdPartyLicense, error) {
	reader := csv.NewReader(strings.NewReader(licensesCSV))
	reader.FieldsPerRecord = 3
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	entries := make([]ThirdPartyLicense, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, ThirdPartyLicense{Component: row[0], URL: row[1], Name: row[2]})
	}
	return entries, nil
}
