// Package export turns a recording into a table someone can open in a
// spreadsheet.
//
// It decodes the recording with the same parser the live link and the replay
// use, so a row is exactly what the page showed at that moment, not a second
// reading of the bytes that could disagree with the first.
package export

import (
	"encoding/csv"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"strings"
	"time"

	"missioncontrol/backend/models/command"
	"missioncontrol/backend/parser"
	"missioncontrol/backend/recording"
)

// StatusCSV writes one row per STATUS answer in the recording at path.
//
// The columns are the telemetry JSON flattened to dotted paths
// (hydraLf.tankBottomPressure, navigator.kalman.altitude, boards.Navigator.ageS),
// so a column means what the same field means on the page. A reading the board
// did not have is an empty cell, never a number, for the same reason the JSON
// has null. The first two columns are when the frame arrived: seconds from the
// start of the recording and the wall clock.
func StatusCSV(path string, w io.Writer) error {
	recs, start, err := recording.ReadAll(path)
	if err != nil {
		return err
	}

	p := parser.NewParser()
	p.NoTimeout = true // a file, not the wire

	var (
		cols  []string
		seen  = map[string]bool{}
		rows  []map[string]string
		times []time.Duration
	)

	for _, rec := range recs {
		// A recorded TX is a command ARX itself sent; only what the boards
		// said is telemetry.
		if rec.Direction != recording.DirRX {
			continue
		}

		for _, b := range rec.Data {
			pkt, err := p.ParseByte(b)
			if err != nil || pkt == nil {
				continue
			}

			res, err := command.ResponseFromPacket(pkt, start.Add(rec.Offset))
			if err != nil {
				continue
			}

			status, ok := res.Data.(command.ParsedStatusResponse)
			if !ok {
				continue
			}

			row := map[string]string{}
			for _, c := range flatten("", reflect.ValueOf(status)) {
				row[c.key] = c.val
				// The union in first-seen order: struct fields come out in
				// declaration order, and only a slice can add a column late.
				if !seen[c.key] {
					seen[c.key] = true
					cols = append(cols, c.key)
				}
			}

			rows = append(rows, row)
			times = append(times, rec.Offset)
		}
	}

	out := csv.NewWriter(w)

	if err := out.Write(append([]string{"t_s", "time_utc"}, cols...)); err != nil {
		return err
	}

	line := make([]string, 2+len(cols))
	for i, row := range rows {
		line[0] = strconv.FormatFloat(times[i].Seconds(), 'f', 3, 64)
		line[1] = start.Add(times[i]).UTC().Format("2006-01-02T15:04:05.000Z")
		for j, c := range cols {
			line[2+j] = row[c]
		}
		if err := out.Write(line); err != nil {
			return err
		}
	}

	out.Flush()
	return out.Error()
}

type cell struct{ key, val string }

// flatten walks a telemetry value into dotted-path cells.
//
// It works from the types rather than from the JSON so that a nil pointer to a
// struct (navigator.orientation before the filter has an attitude) still
// produces its columns, empty, instead of one "orientation" column that later
// rows would contradict.
func flatten(prefix string, v reflect.Value) []cell {
	t := v.Type()

	if t.Kind() == reflect.Pointer && t.Elem().Kind() == reflect.Struct {
		if v.IsNil() {
			return blanks(prefix, t.Elem())
		}
		return flatten(prefix, v.Elem())
	}

	switch t.Kind() {
	case reflect.Struct:
		var out []cell
		for i := range t.NumField() {
			name, ok := fieldName(t.Field(i))
			if !ok {
				continue
			}
			out = append(out, flatten(join(prefix, name), v.Field(i))...)
		}
		return out

	case reflect.Slice, reflect.Array:
		var out []cell
		for i := range v.Len() {
			el := v.Index(i)
			// boards is one entry per board; naming the column after the board
			// keeps it meaning the same board if the list ever changes length,
			// and the name itself is then in the header, not a column.
			if el.Kind() == reflect.Struct {
				if board, ok := boardField(el); ok {
					for _, c := range flatten(join(prefix, board), el) {
						if c.key != join(prefix, board+".board") {
							out = append(out, c)
						}
					}
					continue
				}
			}
			out = append(out, flatten(join(prefix, strconv.Itoa(i)), el)...)
		}
		return out
	}

	return []cell{{prefix, leaf(v)}}
}

// blanks gives a nil struct pointer the same columns a filled one would have.
func blanks(prefix string, t reflect.Type) []cell {
	var out []cell
	for i := range t.NumField() {
		f := t.Field(i)
		name, ok := fieldName(f)
		if !ok {
			continue
		}
		ft := f.Type
		if ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		if ft.Kind() == reflect.Struct {
			out = append(out, blanks(join(prefix, name), ft)...)
		} else {
			out = append(out, cell{join(prefix, name), ""})
		}
	}
	return out
}

func leaf(v reflect.Value) string {
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return ""
		}
		v = v.Elem()
	}

	// Enums as their names: a state column reading "Fill N2O" is what the
	// page says; 4 is a lookup in comms.h.
	switch x := v.Interface().(type) {
	case interface{ ToString() string }:
		return x.ToString()
	case fmt.Stringer:
		return x.String()
	}

	switch v.Kind() {
	case reflect.Float32, reflect.Float64:
		return strconv.FormatFloat(v.Float(), 'f', -1, 64)
	case reflect.Bool:
		return strconv.FormatBool(v.Bool())
	case reflect.String:
		return v.String()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(v.Int(), 10)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return strconv.FormatUint(v.Uint(), 10)
	}

	return fmt.Sprint(v.Interface())
}

func fieldName(f reflect.StructField) (string, bool) {
	if !f.IsExported() {
		return "", false
	}
	tag := strings.Split(f.Tag.Get("json"), ",")[0]
	if tag == "-" {
		return "", false
	}
	if tag == "" {
		return f.Name, true
	}
	return tag, true
}

// boardField returns the value of a struct's `json:"board"` string field.
func boardField(v reflect.Value) (string, bool) {
	t := v.Type()
	for i := range t.NumField() {
		if name, ok := fieldName(t.Field(i)); ok && name == "board" && v.Field(i).Kind() == reflect.String {
			return v.Field(i).String(), true
		}
	}
	return "", false
}

func join(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}
