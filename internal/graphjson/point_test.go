package graphjson

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"github.com/FlavioCFOliveira/GoGraph/cypher/expr"
)

// The point rows of SPEC/DATA_FORMATS.md § Property-Type Mapping, Point values,
// and the criteria that bind them (SPEC/GRAPH.md § Acceptance Criteria, criteria
// 101 and 102; SPEC/WEB.md, criterion 304).
//
// The engine gained the point kind in the release this project pins, and the
// kind reached every surface before anything here named it: a point returned by
// a statement failed the client after the statement's write had committed. These
// tests pin the object the specification gives a point, in the two dimensions
// and at every depth a point can reach — a cell, a list, and a stored property —
// and compare the ENCODED bytes as well as the Go value, because member order and
// the absence of z are properties of the JSON, not of the map.

// TestValue_PointIsThePointObject drives the two-dimensional and the
// three-dimensional point through the mapping and compares both the Go value and
// its JSON encoding against the specification's own two examples.
func TestValue_PointIsThePointObject(t *testing.T) {
	cases := []struct {
		name     string
		in       expr.PointValue
		want     map[string]any
		wantJSON string
	}{
		{
			name:     "a two-dimensional cartesian point carries no z member at all",
			in:       expr.PointValue{SRID: 7203, X: 1.5, Y: -2},
			want:     map[string]any{"srid": int64(7203), "x": 1.5, "y": float64(-2)},
			wantJSON: `{"srid":7203,"x":1.5,"y":-2}`,
		},
		{
			name:     "a three-dimensional geographic point carries z",
			in:       expr.PointValue{SRID: 4979, X: 12.5, Y: 55.25, Z: 30},
			want:     map[string]any{"srid": int64(4979), "x": 12.5, "y": 55.25, "z": float64(30)},
			wantJSON: `{"srid":4979,"x":12.5,"y":55.25,"z":30}`,
		},
		{
			name:     "a two-dimensional geographic point carries no z member",
			in:       expr.PointValue{SRID: 4326, X: -9.1393, Y: 38.7223},
			want:     map[string]any{"srid": int64(4326), "x": -9.1393, "y": 38.7223},
			wantJSON: `{"srid":4326,"x":-9.1393,"y":38.7223}`,
		},
		{
			name:     "a three-dimensional cartesian point with a zero z still carries z",
			in:       expr.PointValue{SRID: 9157, X: 3, Y: 4, Z: 0},
			want:     map[string]any{"srid": int64(9157), "x": float64(3), "y": float64(4), "z": float64(0)},
			wantJSON: `{"srid":9157,"x":3,"y":4,"z":0}`,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Value(c.in, nil)
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("Value(%v) = %#v, want %#v", c.in, got, c.want)
			}
			encoded, err := json.Marshal(got)
			if err != nil {
				t.Fatalf("encoding %#v: %v", got, err)
			}
			if string(encoded) != c.wantJSON {
				t.Errorf("Value(%v) encodes as %s, want %s: the members are srid, x, y and, for a "+
					"three-dimensional point only, z, in that order", c.in, encoded, c.wantJSON)
			}
		})
	}
}

// TestValue_PointNonFiniteCoordinateIsNull pins rule 1: a coordinate the engine
// reports as not finite is written as JSON null, as the float64 row writes one.
func TestValue_PointNonFiniteCoordinateIsNull(t *testing.T) {
	in := expr.PointValue{SRID: 9157, X: math.NaN(), Y: math.Inf(1), Z: math.Inf(-1)}
	got := Value(in, nil)
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("encoding %#v: %v; a non-finite coordinate must map to nil, which encodes, "+
			"rather than to a float64 the encoder refuses", got, err)
	}
	if want := `{"srid":9157,"x":null,"y":null,"z":null}`; string(encoded) != want {
		t.Errorf("Value(%v) encodes as %s, want %s", in, encoded, want)
	}
}

// TestValue_PointAtEveryDepth pins that a point nested in a list, in a stored
// property and in a list stored as a property is mapped exactly as a point
// returned in its own right (SPEC/DATA_FORMATS.md § Graph element mapping, rule 1;
// SPEC/GRAPH.md criterion 101).
func TestValue_PointAtEveryDepth(t *testing.T) {
	office := expr.PointValue{SRID: 7203, X: 3, Y: 4}
	summit := expr.PointValue{SRID: 4979, X: 12.5, Y: 55.25, Z: 30}
	officeJSON := map[string]any{"srid": int64(7203), "x": float64(3), "y": float64(4)}
	summitJSON := map[string]any{"srid": int64(4979), "x": 12.5, "y": 55.25, "z": float64(30)}

	t.Run("inside a list", func(t *testing.T) {
		got := Value(expr.ListValue{office, summit}, nil)
		want := []any{officeJSON, summitJSON}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Value(list of points) = %#v, want %#v", got, want)
		}
	})

	t.Run("as a node property and a list property", func(t *testing.T) {
		n := expr.NodeValue{
			ID:     21,
			Labels: []string{"Place"},
			Properties: expr.MapValue{
				"key":   expr.StringValue("office"),
				"at":    office,
				"route": expr.ListValue{office, summit},
			},
		}
		want := map[string]any{
			"id":     uint64(21),
			"labels": []string{"Place"},
			"properties": map[string]any{
				"key":   "office",
				"at":    officeJSON,
				"route": []any{officeJSON, summitJSON},
			},
		}
		if got := Node(n, nil); !reflect.DeepEqual(got, want) {
			t.Errorf("Node(place) = %#v, want %#v", got, want)
		}
	})

	t.Run("as a relationship property", func(t *testing.T) {
		r := expr.RelationshipValue{
			ID: 5, StartID: 21, EndID: 22, Type: "ROUTE",
			Properties: expr.MapValue{"via": summit},
		}
		got, ok := Relationship(r, nil)["properties"].(map[string]any)
		if !ok {
			t.Fatal("the relationship's properties did not map to map[string]any")
		}
		if !reflect.DeepEqual(got["via"], summitJSON) {
			t.Errorf("relationship property = %#v, want %#v", got["via"], summitJSON)
		}
	})
}

// TestValue_PointIsNotHandedToTheUnmappedHook pins that the point has a row
// here: a caller's Unmapped hook — which the CLI uses to render a path — is never
// asked to render a point, so no surface can publish one in a shape of its own.
func TestValue_PointIsNotHandedToTheUnmappedHook(t *testing.T) {
	hook := func(v expr.Value) any {
		t.Errorf("the Unmapped hook was handed a %v; a point has a row in the shared realisation", v.Kind())
		return nil
	}
	Value(expr.PointValue{SRID: 7203, X: 1, Y: 2}, hook)
}
