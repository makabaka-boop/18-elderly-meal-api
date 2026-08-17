package response

import (
	"encoding/json"
	"net/http"
)

// Standard business codes.
const (
	CodeOK             = 0
	CodeInvalidParam   = 1001
	CodeNotFound       = 1002
	CodeStateConflict  = 1003
	CodeDietConflict   = 1004
	CodeMenuNotAvail   = 1005
	CodePortionInvalid = 1006
	CodeInternal       = 2001
	CodeDBError        = 2002
)

// Body is the unified API response envelope.
type Body struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// BizError carries a business code through service layers.
type BizError struct {
	Code int
	Msg  string
}

func (e *BizError) Error() string { return e.Msg }

func NewBizError(code int, msg string) *BizError { return &BizError{Code: code, Msg: msg} }

// Common constructors.
func ErrInvalidParam(msg string) *BizError { return NewBizError(CodeInvalidParam, msg) }
func ErrNotFound(msg string) *BizError     { return NewBizError(CodeNotFound, msg) }
func ErrState(msg string) *BizError        { return NewBizError(CodeStateConflict, msg) }

func write(w http.ResponseWriter, status int, b Body) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(b)
}

// OK writes a successful response with optional data.
func OK(w http.ResponseWriter, data any) {
	write(w, http.StatusOK, Body{Code: CodeOK, Message: "ok", Data: data})
}

// Page writes a paginated successful response.
func Page(w http.ResponseWriter, items any, total int64, page, size int) {
	OK(w, map[string]any{"items": items, "total": total, "page": page, "page_size": size})
}

// Fail writes an error response derived from a business error.
func Fail(w http.ResponseWriter, err error) {
	if be, ok := err.(*BizError); ok {
		status := http.StatusBadRequest
		switch be.Code {
		case CodeNotFound:
			status = http.StatusNotFound
		case CodeInternal, CodeDBError:
			status = http.StatusInternalServerError
		}
		write(w, status, Body{Code: be.Code, Message: be.Msg})
		return
	}
	write(w, http.StatusInternalServerError, Body{Code: CodeInternal, Message: "internal error"})
}

// FailRaw writes a raw error with the given code and message.
func FailRaw(w http.ResponseWriter, code int, msg string) {
	status := http.StatusBadRequest
	if code == CodeNotFound {
		status = http.StatusNotFound
	} else if code == CodeInternal || code == CodeDBError {
		status = http.StatusInternalServerError
	}
	write(w, status, Body{Code: code, Message: msg})
}
