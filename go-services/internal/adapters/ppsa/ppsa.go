// Package ppsa is the adapter for Ontario's personal property security registry.
package ppsa

import "github.com/Taher13/registration-modernization/go-services/internal/adapters"

// Service is the service name used in submissions and the outbox.
const Service = "ppsa"

// New returns a client for the service at baseURL.
func New(baseURL string) *adapters.Client { return adapters.NewClient(Service, baseURL) }
