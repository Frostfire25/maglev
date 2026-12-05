package gtfs

import (
	"context"
	"testing"

	"github.com/OneBusAway/go-gtfs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"maglev.onebusaway.org/internal/appconf"
	"maglev.onebusaway.org/internal/nulls"
)

func TestFillEmptyRouteShortNames(t *testing.T) {
	lineAndService := []string{" Line", " Service"}
	tests := []struct {
		name          string
		shortName     string
		longName      string
		stripSuffixes []string
		want          string
	}{
		{name: "a listed ending is dropped", longName: "Orange Line", stripSuffixes: lineAndService, want: "Orange"},
		{name: "a later listed ending is dropped", longName: "Foxboro Event Service", stripSuffixes: lineAndService, want: "Foxboro Event"},
		{name: "a name with no listed ending is kept whole", longName: "Lynn Ferry", stripSuffixes: lineAndService, want: "Lynn Ferry"},
		{name: "only one ending is dropped", longName: "Blue Line Service", stripSuffixes: lineAndService, want: "Blue Line"},
		{name: "no suffixes keeps the long name", longName: "Orange Line", want: "Orange Line"},
		{name: "an existing short name is left alone", shortName: "1", longName: "Red Line", stripSuffixes: lineAndService, want: "1"},
		{name: "a blank short name counts as empty", shortName: " ", longName: " Red Line ", stripSuffixes: lineAndService, want: "Red"},
		{name: "an ending is not dropped from a name it would empty", longName: "Line", stripSuffixes: []string{"Line"}, want: "Line"},
		{name: "a route with neither name stays empty", stripSuffixes: lineAndService, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			routes := []gtfs.Route{{Id: "r", Agency: &gtfs.Agency{Id: "a"}, ShortName: tt.shortName, LongName: tt.longName}}

			fillEmptyRouteShortNames(routes, appconf.RouteShortNameFallback{StripSuffixes: tt.stripSuffixes})

			assert.Equal(t, tt.want, routes[0].ShortName)
		})
	}
}

// TestFillEmptyRouteShortNamesWarnsAboutSharedNames checks that a new name
// another route of the agency already has is kept and logged.
func TestFillEmptyRouteShortNamesWarnsAboutSharedNames(t *testing.T) {
	const warning = "another route of the agency already has"
	subway, bus := &gtfs.Agency{Id: "subway"}, &gtfs.Agency{Id: "bus"}
	tests := []struct {
		name        string
		otherRoute  gtfs.Route
		wantWarning bool
	}{
		{name: "same agency, differing in case", otherRoute: gtfs.Route{Id: "shuttle", Agency: subway, ShortName: "ORANGE"}, wantWarning: true},
		{name: "same agency, also filled", otherRoute: gtfs.Route{Id: "shuttle", Agency: subway, LongName: "Orange Service"}, wantWarning: true},
		{name: "another agency", otherRoute: gtfs.Route{Id: "shuttle", Agency: bus, ShortName: "Orange"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logOutput := captureStructuredLogOutput(t)
			routes := []gtfs.Route{{Id: "orange-line", Agency: subway, LongName: "Orange Line"}, tt.otherRoute}

			fillEmptyRouteShortNames(routes, appconf.RouteShortNameFallback{StripSuffixes: []string{" Line", " Service"}})

			assert.Equal(t, "Orange", routes[0].ShortName, "a shared name is still given")
			if !tt.wantWarning {
				assert.NotContains(t, logOutput.String(), warning)
				return
			}
			assert.Contains(t, logOutput.String(), warning)
			assert.Contains(t, logOutput.String(), `"orange-line"`)
		})
	}
}

// TestReloadStaticReimportsWhenRouteShortNameFallbackChanges checks that
// turning the fallback on re-imports a feed the database already holds, and
// that the stored route then has the new name.
func TestReloadStaticReimportsWhenRouteShortNameFallbackChanges(t *testing.T) {
	ctx := context.Background()
	manager := createTestManagerWithGTFSFiles(t, map[string]string{
		"agency.txt": "agency_id,agency_name,agency_url,agency_timezone\n" +
			"A,Test Transit,https://test.com,America/New_York\n",
		"routes.txt": "route_id,agency_id,route_short_name,route_long_name,route_type\n" +
			"Orange,A,,Orange Line,1\n",
		"calendar.txt": "service_id,monday,tuesday,wednesday,thursday,friday,saturday,sunday,start_date,end_date\n" +
			"WD,1,1,1,1,1,0,0,20240101,20991231\n",
		"stops.txt": "stop_id,stop_name,stop_lat,stop_lon\n" +
			"S1,One,42.36,-71.06\n" +
			"S2,Two,42.37,-71.07\n",
		"trips.txt": "route_id,service_id,trip_id\n" +
			"Orange,WD,T1\n",
		"stop_times.txt": "trip_id,arrival_time,departure_time,stop_id,stop_sequence\n" +
			"T1,08:00:00,08:00:00,S1,1\n" +
			"T1,08:10:00,08:10:00,S2,2\n",
	})
	storedShortName := func() string {
		route, err := manager.GtfsDB.Queries.GetRoute(ctx, "Orange")
		require.NoError(t, err)
		return nulls.StringOrEmpty(route.ShortName)
	}
	require.Empty(t, storedShortName(), "the feed's own short name is stored while the fallback is off")

	manager.config.RouteShortNameFallback = &appconf.RouteShortNameFallback{StripSuffixes: []string{" Line"}}
	changed, err := manager.ReloadStatic(ctx)
	require.NoError(t, err)
	assert.True(t, changed, "turning the fallback on re-imports the same feed")
	assert.Equal(t, "Orange", storedShortName())

	changed, err = manager.ReloadStatic(ctx)
	require.NoError(t, err)
	assert.False(t, changed, "an unchanged feed and fallback are not imported again")
	assert.Equal(t, "Orange", storedShortName())
}
