// Package web downloads files.
package web

import (
	"net"
	"net/http"
	"time"
)

// Client gives up on a server that does not answer after a few seconds and tries the next
// one. Some networks cannot reach every server of GitHub or Google.
var Client = &http.Client{
	Timeout: 5 * time.Minute,
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second}).DialContext, // shared by all addresses
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		ForceAttemptHTTP2:     true,
	},
}

// Get tries an address up to three times.
func Get(req *http.Request) (res *http.Response, err error) {
	for try := 0; try < 3; try++ {
		time.Sleep(time.Duration(try) * time.Second)
		if res, err = Client.Do(req); err == nil && res.StatusCode < 500 {
			return res, nil
		}
		if err == nil && try < 2 {
			res.Body.Close()
		}
	}
	return res, err
}
