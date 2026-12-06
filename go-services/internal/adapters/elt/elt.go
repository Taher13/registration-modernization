// Package elt is the adapter for the electronic lien and title network used by US states.
package elt

import "github.com/Taher13/registration-modernization/go-services/internal/adapters"

// Service is the service name used in submissions and the outbox.
const Service = "elt"

// New returns a client for the service at baseURL.
func New(baseURL string) *adapters.Client { return adapters.NewClient(Service, baseURL) }
