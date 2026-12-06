// Package dmv is the adapter for the state DMV (registrations, titles, temp tags).
package dmv

import "github.com/Taher13/registration-modernization/go-services/internal/adapters"

// Service is the service name used in submissions and the outbox.
const Service = "dmv"

// New returns a client for the service at baseURL.
func New(baseURL string) *adapters.Client { return adapters.NewClient(Service, baseURL) }
