package rules

// powertrains mirrors rails-app/config/vehicle_models.yml.
var powertrains = map[string]string{
	"Sable":         "ev",
	"Sable Touring": "ev",
	"Kestrel":       "ev",
	"Kestrel Range": "phev",
	"Talon":         "hybrid",
	"Talon Sport":   "gas",
}

// PowertrainFor returns the model's powertrain; unknown models are "gas".
func PowertrainFor(model string) string {
	if p, ok := powertrains[model]; ok {
		return p
	}
	return "gas"
}
