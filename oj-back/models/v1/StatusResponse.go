package v1_models

// StatusResponse is the wrapper for all API responses
type StatusResponse struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"` // Nullable for error responses
	Error   *ApiError   `json:"error,omitempty"`
}

// ApiError contains structured error details
type ApiError struct {
	Message string            `json:"message"`
	Details map[string]string `json:"details,omitempty"` // Useful for field-specific validation errors
}
