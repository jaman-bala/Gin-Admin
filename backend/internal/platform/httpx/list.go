package httpx

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/apperr"
	"github.com/jaman-bala/Gin-Admin/backend/internal/platform/paging"

	"github.com/gin-gonic/gin"
	"uuid"
)

// maxPage keeps (page-1)*limit far away from integer overflow in the OFFSET.
const maxPage = math.MaxInt32

// ParseListQuery reads the list parameters shared by every list endpoint:
//
//	page   default 1, integer >= 1
//	limit  default paging.DefaultLimit, integer 1..paging.MaxLimit
//	sort   comma-separated API field names, "-" prefix = descending, at most
//	       paging.MaxSortFields, each one of allowedSort
//
// Parsing is strict: a bad value is a 400 VALIDATION_FAILED with one detail
// per offending parameter, never silently replaced by a default (the client
// would get a different page than it asked for). An empty parameter counts as
// absent. An empty sort leaves Query.Sort empty: the repository applies its
// default order.
func ParseListQuery(c *gin.Context, allowedSort ...string) (paging.Query, error) {
	q := paging.Query{Page: 1, Limit: paging.DefaultLimit}
	var details []apperr.FieldError

	if raw := c.Query("page"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > maxPage {
			details = append(details, apperr.FieldError{Field: "page", Code: "invalid", Message: "must be a positive integer"})
		} else {
			q.Page = n
		}
	}

	if raw := c.Query("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > paging.MaxLimit {
			details = append(details, apperr.FieldError{
				Field: "limit", Code: "invalid",
				Message: "must be an integer between 1 and " + strconv.Itoa(paging.MaxLimit),
			})
		} else {
			q.Limit = n
		}
	}

	if raw := c.Query("sort"); raw != "" {
		sort, detail, ok := parseSort(raw, allowedSort)
		if ok {
			q.Sort = sort
		} else {
			details = append(details, detail)
		}
	}

	if len(details) > 0 {
		return paging.Query{}, apperr.Validation(details...)
	}
	return q, nil
}

// parseSort parses "a,-b" into sort keys. The client's text is never echoed
// back in the message: it is unbounded and goes into logs and UIs.
func parseSort(raw string, allowed []string) ([]paging.Sort, apperr.FieldError, bool) {
	invalid := apperr.FieldError{
		Field: "sort", Code: "invalid",
		Message: "allowed fields: " + strings.Join(allowed, ", ") + `; prefix with "-" for descending`,
	}
	parts := strings.Split(raw, ",")
	if len(parts) > paging.MaxSortFields {
		invalid.Message = "at most " + strconv.Itoa(paging.MaxSortFields) + " sort fields"
		return nil, invalid, false
	}
	out := make([]paging.Sort, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		name, desc := strings.CutPrefix(p, "-")
		if !slices.Contains(allowed, name) {
			return nil, invalid, false
		}
		out = append(out, paging.Sort{Field: name, Desc: desc})
	}
	return out, apperr.FieldError{}, true
}

// QueryBool reads an optional boolean filter. Only "true" and "false" are
// accepted: "1", "yes" or a typo must not silently mean false.
func QueryBool(c *gin.Context, name string) (*bool, error) {
	switch c.Query(name) {
	case "":
		return nil, nil
	case "true":
		v := true
		return &v, nil
	case "false":
		v := false
		return &v, nil
	default:
		return nil, apperr.Validation(apperr.FieldError{Field: name, Code: "invalid", Message: "must be true or false"})
	}
}

// QueryUUID reads an optional UUID filter. A malformed value is rejected
// instead of being ignored, which would widen the result to "everything".
func QueryUUID(c *gin.Context, name string) (*uuid.UUID, error) {
	raw := c.Query(name)
	if raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, apperr.Validation(apperr.FieldError{Field: name, Code: "invalid", Message: "must be a valid UUID"})
	}
	return &id, nil
}
