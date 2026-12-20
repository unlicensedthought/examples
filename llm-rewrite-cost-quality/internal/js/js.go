// Package js holds the JavaScript value semantics the harness's file formats and
// reports depend on: key order, number formatting, string coercion and collation.
// The golden files under testdata were written by the original Node implementation.
package js

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

type undefined struct{}

// Undefined is the value of a missing key.
var Undefined any = undefined{}

// Object is a JSON object that keeps insertion order.
type Object struct {
	keys []string
	m    map[string]any
}

func NewObject() *Object { return &Object{m: map[string]any{}} }

// Set stores v under k. Setting Undefined leaves the key out, as JSON.stringify would.
func (o *Object) Set(k string, v any) {
	if v == Undefined {
		return
	}
	if _, ok := o.m[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.m[k] = v
}

// Get returns the value under k, or Undefined. A nil Object has no keys.
func (o *Object) Get(k string) any {
	if o != nil {
		if v, ok := o.m[k]; ok {
			return v
		}
	}
	return Undefined
}

func arrayIndex(k string) (uint64, bool) {
	n, err := strconv.ParseUint(k, 10, 32)
	return n, err == nil && n < math.MaxUint32 && strconv.FormatUint(n, 10) == k
}

// Keys lists keys in JavaScript property order: array indexes ascending, then insertion order.
func (o *Object) Keys() []string {
	var idx, rest []string
	for _, k := range o.keys {
		if _, ok := arrayIndex(k); ok {
			idx = append(idx, k)
		} else {
			rest = append(rest, k)
		}
	}
	sort.Slice(idx, func(i, j int) bool {
		a, _ := arrayIndex(idx[i])
		b, _ := arrayIndex(idx[j])
		return a < b
	})
	return append(idx, rest...)
}

// Parse reads one JSON document into nil, bool, float64, string, []any or *Object.
// Input Go could not carry without altering it is rejected.
func Parse(b []byte) (any, error) {
	if !utf8.Valid(b) {
		return nil, errors.New("invalid UTF-8")
	}
	if !json.Valid(b) {
		var v any
		if err := json.Unmarshal(b, &v); err != nil {
			return nil, fmt.Errorf("invalid JSON: %w", err)
		}
		return nil, errors.New("invalid JSON")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	replaced := false
	v, err := parseValue(d, &replaced)
	if err != nil {
		return nil, err
	}
	if replaced && !bytes.ContainsRune(b, utf8.RuneError) && !bytes.Contains(bytes.ToLower(b), []byte(`�`)) {
		return nil, errors.New("unpaired surrogate escape in JSON string")
	}
	return v, nil
}

func parseValue(d *json.Decoder, replaced *bool) (any, error) {
	t, err := d.Token()
	if err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return nil, err
	}
	switch x := t.(type) {
	case json.Number:
		f, err := strconv.ParseFloat(string(x), 64)
		if err != nil {
			return nil, fmt.Errorf("number %s out of range", x)
		}
		return f, nil
	case string:
		if strings.ContainsRune(x, utf8.RuneError) {
			*replaced = true
		}
		return x, nil
	case json.Delim:
		if x == '[' {
			a := []any{}
			for d.More() {
				v, err := parseValue(d, replaced)
				if err != nil {
					return nil, err
				}
				a = append(a, v)
			}
			_, err := d.Token()
			return a, err
		}
		o := NewObject()
		for d.More() {
			k, err := parseValue(d, replaced)
			if err != nil {
				return nil, err
			}
			v, err := parseValue(d, replaced)
			if err != nil {
				return nil, err
			}
			o.Set(k.(string), v)
		}
		_, err := d.Token()
		return o, err
	default:
		return x, nil
	}
}

// Stringify is JSON.stringify(v, null, indent).
func Stringify(v any, indent string) string {
	var b strings.Builder
	write(&b, v, indent, "")
	return b.String()
}

func write(b *strings.Builder, v any, indent, pad string) {
	inner := pad + indent
	nl := func(p string) {
		if indent != "" {
			b.WriteByte('\n')
			b.WriteString(p)
		}
	}
	switch x := v.(type) {
	case nil, undefined:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(x))
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			b.WriteString("null")
		} else {
			b.WriteString(NumberString(x))
		}
	case string:
		quote(b, x)
	case []any:
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			nl(inner)
			write(b, e, indent, inner)
		}
		if len(x) > 0 {
			nl(pad)
		}
		b.WriteByte(']')
	case *Object:
		b.WriteByte('{')
		keys := x.Keys()
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			nl(inner)
			quote(b, k)
			b.WriteByte(':')
			if indent != "" {
				b.WriteByte(' ')
			}
			write(b, x.m[k], indent, inner)
		}
		if len(keys) > 0 {
			nl(pad)
		}
		b.WriteByte('}')
	default:
		panic(fmt.Sprintf("js.Stringify: unsupported type %T", v))
	}
}

func quote(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
}

// NumberString is String(x).
func NumberString(x float64) string {
	switch {
	case math.IsNaN(x):
		return "NaN"
	case math.IsInf(x, 1):
		return "Infinity"
	case math.IsInf(x, -1):
		return "-Infinity"
	case x == 0:
		return "0"
	}
	if a := math.Abs(x); a >= 1e-6 && a < 1e21 {
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	mant, exp, _ := strings.Cut(strconv.FormatFloat(x, 'e', -1, 64), "e")
	n, _ := strconv.Atoi(exp)
	return fmt.Sprintf("%se%+d", mant, n)
}

// ToFixed is x.toFixed(digits): ties on the exact binary value round away from zero,
// where strconv rounds them to even.
func ToFixed(x float64, digits int) string {
	if math.IsNaN(x) || math.Abs(x) >= 1e21 {
		return NumberString(x)
	}
	r := new(big.Rat).SetFloat64(math.Abs(x))
	r.Mul(r, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil)))
	r.Add(r, big.NewRat(1, 2))
	s := new(big.Int).Quo(r.Num(), r.Denom()).String()
	if digits > 0 {
		if len(s) <= digits {
			s = strings.Repeat("0", digits+1-len(s)) + s
		}
		s = s[:len(s)-digits] + "." + s[len(s)-digits:]
	}
	if x < 0 {
		s = "-" + s
	}
	return s
}

// Round is Math.round: halves go toward +Infinity.
func Round(x float64) float64 {
	f := math.Floor(x)
	if x-f >= 0.5 {
		f++
	}
	return f
}

// String is the template-literal coercion of v.
func String(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case undefined:
		return "undefined"
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return NumberString(x)
	case string:
		return x
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			if e != nil && e != Undefined {
				parts[i] = String(e)
			}
		}
		return strings.Join(parts, ",")
	default:
		return "[object Object]"
	}
}

// Truthy is Boolean(v).
func Truthy(v any) bool {
	switch x := v.(type) {
	case nil, undefined:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && !math.IsNaN(x)
	case string:
		return x != ""
	}
	return true
}

// Nullish reports whether v is null or undefined.
func Nullish(v any) bool { return v == nil || v == Undefined }

// Coalesce is a ?? b ?? ...
func Coalesce(vs ...any) any {
	for _, v := range vs[:len(vs)-1] {
		if !Nullish(v) {
			return v
		}
	}
	return vs[len(vs)-1]
}

// Key identifies v the way a Map or Set does. Objects and arrays are identified by pointer.
func Key(v any) string {
	switch x := v.(type) {
	case []any:
		return fmt.Sprintf("array:%p:%d", x, len(x))
	case *Object:
		return fmt.Sprintf("object:%p", x)
	}
	return fmt.Sprintf("%T:%s", v, String(v))
}

// StrictEqual is a === b for parsed JSON values.
func StrictEqual(a, b any) bool {
	switch a.(type) {
	case []any, *Object:
		return false
	}
	switch b.(type) {
	case []any, *Object:
		return false
	}
	return a == b
}

// Len is s.length: UTF-16 code units.
func Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// IsSpace reports membership in the set String.prototype.trim and \s use.
func IsSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// Trim is s.trim().
func Trim(s string) string { return strings.TrimFunc(s, IsSpace) }

// Sort orders strings as Array.prototype.sort does without a comparator.
func Sort(s []string) {
	slices.SortStableFunc(s, func(a, b string) int {
		return slices.Compare(utf16.Encode([]rune(a)), utf16.Encode([]rune(b)))
	})
}

var (
	collatorMu sync.Mutex
	collator   = collate.New(language.Und)
)

// LocaleCompare is a.localeCompare(b) in the root locale.
func LocaleCompare(a, b string) int {
	collatorMu.Lock()
	defer collatorMu.Unlock()
	return collator.CompareString(a, b)
}
