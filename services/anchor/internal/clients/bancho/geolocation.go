package bancho

import (
	"math"
	"strings"
	"time"

	"github.com/osuTitanic/titanic/internal/location"
)

func (client *ClientBase) UpdateGeolocation(showCity bool, provider location.Provider) error {
	geo, err := provider.Resolve(client.Identifier)
	if err != nil {
		return err
	}

	// TODO: Not sure if this works yet. The client provides it on login so we don't really have to do this.
	// client.timezone = timezoneOffset(geo.Timezone)

	client.country = strings.ToUpper(geo.CountryCode)
	client.city = ""

	coarseLat, coarseLon := coarseLocation(geo.Latitude, geo.Longitude)
	client.latitude = float32(coarseLat)
	client.longitude = float32(coarseLon)

	if showCity {
		// use precise lat / lon for when client enables city sharing
		client.city = geo.City
		client.latitude = float32(geo.Latitude)
		client.longitude = float32(geo.Longitude)
	}
	return nil
}

func coarseLocation(lat, lon float64) (float64, float64) {
	const grid = 0.5 // degrees - should increase for a broader area
	return math.Round(lat/grid) * grid, math.Round(lon/grid) * grid
}

func timezoneOffset(tz string) int8 {
	loc, _ := time.LoadLocation(tz)
	_, offset := time.Now().In(loc).Zone()
	return int8(offset / 3600)
}
