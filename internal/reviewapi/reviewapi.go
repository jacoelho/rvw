// Package reviewapi is the wire format of the review server's JSON API: the request and reply bodies,
// the header names and the fixed values. It holds data only; the server owns every rule about it.
package reviewapi

// GenerationHeader names the generation a client shows, on requests, and the current one, on a 409
// reply to a request from another (REQ-SES-015).
const GenerationHeader = "Rvw-Generation"
