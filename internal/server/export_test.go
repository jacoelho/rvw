package server

import "net/http"

// HandlerForTest returns the handler Run would serve for a listener bound to addr.
func (s *Server) HandlerForTest(addr string) http.Handler {
	handler, err := s.handler(addr)
	if err != nil {
		panic(err)
	}
	return handler
}
