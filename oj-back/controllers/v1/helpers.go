package v1

import (
	"errors"
	v1models "sust-oj/back/models/v1"

	"github.com/go-playground/validator/v10"
)

func HandleValidationError(err error) v1models.StatusResponse {
	details := make(map[string]string)

	var vErr validator.ValidationErrors
	if errors.As(err, &vErr) {
		for _, f := range vErr {
			details[f.Field()] = "Failed on tag: " + f.Tag()
		}
	}

	return v1models.StatusResponse{
		Success: false,
		Error: &v1models.ApiError{
			Message: "Validation failed",
			Details: details,
		},
	}
}
