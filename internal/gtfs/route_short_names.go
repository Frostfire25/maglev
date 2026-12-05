package gtfs

import (
	"log/slog"
	"strings"

	"github.com/OneBusAway/go-gtfs"
	"maglev.onebusaway.org/internal/appconf"
	"maglev.onebusaway.org/internal/logging"
)

// fillEmptyRouteShortNames gives each route without a short name one made
// from its long name, for clients that label a route by its short name.
// Routes that have a short name are left alone.
//
// A new name that another route of the agency already goes by is kept and
// logged. GTFS doesn't require short names to be unique, and failing the
// import over one would stop the feed from updating.
func fillEmptyRouteShortNames(routes []gtfs.Route, fallback appconf.RouteShortNameFallback) {
	var filled []*gtfs.Route
	for i := range routes {
		route := &routes[i]
		if strings.TrimSpace(route.ShortName) != "" {
			continue
		}
		route.ShortName = shortNameFromLongName(route.LongName, fallback.StripSuffixes)
		if route.ShortName != "" {
			filled = append(filled, route)
		}
	}

	logger := slog.Default().With(slog.String("component", "gtfs_loader"))
	logging.LogOperation(logger, "route_short_names_filled", slog.Int("routes", len(filled)))
	if shared := routeIDsSharingShortName(routes, filled); len(shared) > 0 {
		logger.Warn("route short name fallback gave routes a name that another route of the agency already has",
			slog.Any("route_ids", shared))
	}
}

// shortNameFromLongName returns longName without the first of stripSuffixes
// it ends with. A suffix that would leave nothing is not dropped.
func shortNameFromLongName(longName string, stripSuffixes []string) string {
	name := strings.TrimSpace(longName)
	for _, suffix := range stripSuffixes {
		stripped, hasSuffix := strings.CutSuffix(name, suffix)
		stripped = strings.TrimSpace(stripped)
		if hasSuffix && stripped != "" {
			return stripped
		}
	}
	return name
}

// agencyShortName is a route's short name within its agency, in lower case,
// so that names differing only in case count as the same.
type agencyShortName struct {
	agencyID  string
	shortName string
}

func agencyShortNameOf(route *gtfs.Route) agencyShortName {
	return agencyShortName{agencyID: route.Agency.Id, shortName: strings.ToLower(route.ShortName)}
}

// routeIDsSharingShortName returns the IDs of the filled routes whose short
// name another route of the same agency also has.
func routeIDsSharingShortName(routes []gtfs.Route, filled []*gtfs.Route) []string {
	routeCounts := make(map[agencyShortName]int, len(routes))
	for i := range routes {
		routeCounts[agencyShortNameOf(&routes[i])]++
	}

	var shared []string
	for _, route := range filled {
		if routeCounts[agencyShortNameOf(route)] > 1 {
			shared = append(shared, route.Id)
		}
	}
	return shared
}
