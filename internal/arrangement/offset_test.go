package arrangement

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSavedLayoutRemovesSharedOffset(t *testing.T) {
	m := prepared(t, sample())
	want := Profile{
		"EXTERNAL": {X: 0, Y: 0, Primary: true},
		"LAPTOP":   {X: 3072, Y: 521},
	}
	for _, offset := range []Position{{X: 6144}, {X: -12000, Y: -9000}, {X: 300, Y: 800}, {}} {
		req := SaveRequest{
			Fingerprint: Fingerprint(m), Primary: "DP-6",
			Monitors: []Placement{
				{Name: "DP-6", X: offset.X, Y: offset.Y},
				{Name: "eDP-1", X: offset.X + 3072, Y: offset.Y + 521},
			},
		}
		got, err := FromRequest(m, req)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("offset %+v: got %v, want %v (error: %v)", offset, got, want, err)
		}
	}
}

func TestSavedLayoutKeepsGapsAndSplitOrigin(t *testing.T) {
	m := prepared(t, sample())
	req := SaveRequest{Fingerprint: Fingerprint(m), Monitors: []Placement{
		{Name: "DP-6", X: -6000, Y: 4000},
		{Name: "eDP-1", X: -2000, Y: 3000},
	}}
	got, err := FromRequest(m, req)
	want := Profile{"EXTERNAL": {X: 0, Y: 1000}, "LAPTOP": {X: 4000, Y: 0}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
	// There is intentionally no monitor at (0,0); the bounding rectangle is anchored.
	single := m[:1]
	req = SaveRequest{Fingerprint: Fingerprint(single), Primary: "eDP-1", Monitors: []Placement{{Name: "eDP-1", X: 9216, Y: -521}}}
	got, err = FromRequest(single, req)
	if err != nil || got["LAPTOP"] != (Position{Primary: true}) {
		t.Fatal(got, err)
	}
}

func TestSaveOffsetPersistsAppliesAndPreservesOtherProfiles(t *testing.T) {
	a, raw, dir := fixture(t)
	ctx := context.Background()
	other := Profile{"OTHER": {X: 1234, Y: -567, Primary: true}}
	if _, err := WriteProfiles(a.Path, Profiles{"OTHER": other}); err != nil {
		t.Fatal(err)
	}
	for i := range raw {
		raw[i].X += 6144
		raw[i].Y += 250
	}
	data, _ := json.Marshal(raw)
	if err := os.WriteFile(filepath.Join(dir, "monitors.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := a.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for i := range raw {
		raw[i].X -= 6144
		raw[i].Y -= 250
	}
	data, _ = json.Marshal(raw)
	if err := os.WriteFile(filepath.Join(dir, "next.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	result := a.Save(ctx, currentRequest(snapshot, "DP-6"))
	if !result.OK || !result.Saved || !result.Applied || result.Backup == "" || result.Snapshot == nil {
		t.Fatal(result)
	}
	profiles, _, err := ReadProfiles(ctx, a.Path, "lua")
	if err != nil || !reflect.DeepEqual(profiles["OTHER"], other) || profiles[snapshot.Key]["LAPTOP"].X != 0 || profiles[snapshot.Key]["EXTERNAL"].X != 1536 || !profiles[snapshot.Key]["EXTERNAL"].Primary {
		t.Fatal(profiles, err)
	}
	// Saving the already-normalized snapshot again must not create another backup.
	result = a.Save(ctx, currentRequest(*result.Snapshot, "DP-6"))
	if !result.OK || result.Backup != "" {
		t.Fatal(result)
	}
}

func TestOffsetNormalizationStillEnforcesCoordinateLimits(t *testing.T) {
	m := prepared(t, sample())
	req := SaveRequest{Fingerprint: Fingerprint(m), Monitors: []Placement{
		{Name: "DP-6", X: -65536, Y: 0},
		{Name: "eDP-1", X: 65536, Y: 0},
	}}
	if _, err := FromRequest(m, req); err == nil {
		t.Fatal("accepted a layout whose normalized coordinates exceed the limit")
	}
	req.Monitors[0].X = 65537
	req.Monitors[1].X = 70000
	if _, err := FromRequest(m, req); err == nil {
		t.Fatal("normalization bypassed original coordinate limits")
	}
}
