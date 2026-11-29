package http

import (
	"fmt"
	"net/http"
	"strconv"
)

const maxPageLimit = 200

// pageWindow is the LIMIT/OFFSET window a list request asks for.
type pageWindow struct {
	Limit, Offset int
	explicit      bool
}

// pageOf reads ?page= and ?limit=. Without ?limit= the endpoint's long-standing cap (fallback) applies so
// existing pages keep receiving the rows they always did; an explicit limit is clamped to maxPageLimit.
func pageOf(r *http.Request, fallback int) pageWindow {
	q := r.URL.Query()
	limit, explicit := fallback, false
	if v, err := strconv.Atoi(q.Get("limit")); err == nil && v > 0 {
		limit, explicit = min(v, maxPageLimit), true
	}
	page, err := strconv.Atoi(q.Get("page"))
	if err != nil || page < 1 {
		page = 1
	} else {
		explicit = true
	}
	return pageWindow{Limit: limit, Offset: (page - 1) * limit, explicit: explicit}
}

// sql returns the LIMIT/OFFSET clause with placeholders numbered after argCount existing arguments, plus the two values.
func (p pageWindow) sql(argCount int) (string, []interface{}) {
	return fmt.Sprintf(` LIMIT $%d OFFSET $%d`, argCount+1, argCount+2), []interface{}{p.Limit, p.Offset}
}

// withPage appends ordering and the window to a base query and returns the arguments to run it with.
func (p pageWindow) withPage(query, orderBy string, args []interface{}) (string, []interface{}) {
	clause, extra := p.sql(len(args))
	return query + ` ORDER BY ` + orderBy + clause, append(append([]interface{}{}, args...), extra...)
}

// setTotal publishes the unpaged row count as X-Total-Count. It is only computed when the client asked for a page,
// so plain list calls do not pay for a second query.
func (s *Server) setTotal(w http.ResponseWriter, r *http.Request, p pageWindow, query string, args []interface{}) bool {
	if !p.explicit {
		return true
	}
	var total int
	if err := scanOptional(s.DB.QueryRow(`SELECT COUNT(*) FROM (`+query+`) counted`, args...), &total); err != nil {
		internalError(w, r, err)
		return false
	}
	w.Header().Set("X-Total-Count", strconv.Itoa(total))
	return true
}
