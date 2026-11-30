package account

import (
	"context"
	"net/http"

	"msime/core/base/serde"
	"msime/core/base/text"
)

const maxDataSummarySections = 32

type DataSection struct {
	_     serde.Serde `serde:"DataSection"`
	ID    string      `serde:"id" json:"id"`
	Bytes int64       `serde:"bytes" json:"bytes"`
	Items int64       `serde:"items" json:"items"`
}

type DataSummary struct {
	_        serde.Serde   `serde:"DataSummary"`
	Bytes    int64         `serde:"bytes" json:"bytes"`
	Sections []DataSection `serde:"sections" json:"sections"`
}

func validateDataSummary(summary DataSummary) error {
	if summary.Bytes < 0 || len(summary.Sections) > maxDataSummarySections {
		return Unavailable
	}
	for _, section := range summary.Sections {
		if section.ID == "" || len(section.ID) > 32 || !validDataSectionID(section.ID) || section.Bytes < 0 || section.Items < 0 {
			return Unavailable
		}
	}
	return nil
}

func validDataSectionID(value string) bool {
	for i := range len(value) {
		b := value[i]
		if !(b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '_' || b == '-') {
			return false
		}
	}
	return true
}

func (c *BackendClient) DataSummary(ctx context.Context, accessToken string) (DataSummary, error) {
	if !text.IsLowerHex(accessToken, 64) {
		return DataSummary{}, Failure{Err: Invalid}
	}
	value, err := requestJSON[DataSummary](ctx, c, http.MethodGet, "/v1/users/me/data", &accessToken, nil, jsonPolicy(), true)
	if err == nil {
		err = accountFailure(validateDataSummary(value), true)
	}
	return value, err
}
