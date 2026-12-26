//go:build !debug

package server

import "net/http"

const pprofEnabled = false

func registerPProfRoutes(_ *http.ServeMux) {}
