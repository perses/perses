// Copyright The Perses Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package index

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
)

// gjson doesn't give the path of the values it returns when the key contains a modifier like @dig,
// as the modifier builds a new JSON document with the values found.
// To know where each indexed value comes from, the index keys are split into steps,
// and the document is walked step by step while keeping track of the path.

type keyStepKind int

const (
	// fieldStep selects a value with consecutive components, each selecting the value of an object key, or of an array
	// item when the component is a number.
	fieldStep keyStepKind = iota
	// arrayItemsStep (#) selects every item of an array, or the value of the "#" key of an object.
	arrayItemsStep
	// digStep (@dig:<key>) selects the values matching the key at any depth.
	digStep
)

type keyStep struct {
	kind keyStepKind
	// key is the rest of the key from this step, as written, used to get the values with gjson when their path can't be
	// determined (see fieldsBuilder.extractFields).
	key string
	// raw is the components of a fieldStep as written in the key, used to get the value with gjson.
	raw string
	// names are the unescaped components of a fieldStep, used in the path of the values.
	names []string
	// dig is the key to find at any depth, for a digStep.
	dig []keyStep
}

const digModifier = "@dig:"

// compileKey splits an index key into steps. Consecutive field components are grouped in a single step, evaluated at
// once as gjson does: it doesn't look for the next components inside a string, e.g. the key a.0 selects nothing in
// {"a": "[1]"}.
// It returns an error when the key uses a gjson syntax for which the path of the values can't be determined:
// wildcards, queries, multipaths, literals, pipes, including escaped ones, modifiers other than @dig, JSON arguments of
// @dig, numbers with leading zeros or out of the range of int, and escaped dots followed by [, { or @.
func compileKey(key string) ([]keyStep, error) {
	if len(key) == 0 {
		return nil, errors.New("empty key")
	}
	var steps []keyStep
	for rest := key; len(rest) > 0; {
		if arg, isDig := strings.CutPrefix(rest, digModifier); isDig {
			// gjson ends the argument of a modifier at the first pipe, even when it is escaped.
			if strings.Contains(arg, "|") {
				return nil, errors.New("pipes are not supported")
			}
			// gjson parses an argument starting with {, [ or " as JSON, and evaluates the rest of the key on the array
			// of the values found: @dig:"a".0 selects the first value found for the key "a", quotes included.
			if len(arg) > 0 && strings.IndexByte(`{["`, arg[0]) >= 0 {
				return nil, errors.New("JSON arguments of @dig are not supported")
			}
			dig, err := compileKey(arg)
			if err != nil {
				return nil, fmt.Errorf("invalid argument of %s: %w", digModifier, err)
			}
			return append(steps, keyStep{kind: digStep, key: rest, dig: dig}), nil
		}
		raw, name, next, err := nextComponent(rest)
		if err != nil {
			return nil, err
		}
		last := len(steps) - 1
		if raw == "#" {
			steps = append(steps, keyStep{kind: arrayItemsStep, key: rest})
		} else if last >= 0 && steps[last].kind == fieldStep {
			// The components are separated by a single dot.
			steps[last].raw = steps[last].key[:len(steps[last].raw)+1+len(raw)]
			steps[last].names = append(steps[last].names, name)
		} else {
			steps = append(steps, keyStep{kind: fieldStep, key: rest, raw: raw, names: []string{name}})
		}
		rest = next
	}
	return steps, nil
}

// nextComponent returns the first component of the key, as written and unescaped, and the rest of the key.
func nextComponent(key string) (raw, name, rest string, err error) {
	switch key[0] {
	case '@', '{', '[', '!':
		return "", "", "", fmt.Errorf("unsupported syntax %q", key)
	}
	var unescaped strings.Builder
	i := 0
	for ; i < len(key) && key[i] != '.'; i++ {
		switch key[i] {
		case '\\':
			if i+1 == len(key) {
				return "", "", "", errors.New("the key ends with an escape character")
			}
			i++
			// gjson ignores the escape characters of a component evaluated on an array: an escaped pipe, or an escaped
			// dot followed by [, { or a modifier, is a pipe there, which can select values that aren't in the document.
			switch {
			case key[i] == '|':
				return "", "", "", errors.New("escaped pipes are not supported")
			case key[i] == '.' && i+1 < len(key) && strings.IndexByte("[{@", key[i+1]) >= 0:
				return "", "", "", fmt.Errorf("escaped dots followed by %q are not supported", key[i+1])
			}
			unescaped.WriteByte(key[i])
			continue
		case '|':
			return "", "", "", errors.New("pipes are not supported")
		case '*', '?':
			// gjson selects the first key matching a wildcard for which the rest of the path exists,
			// which can't be determined step by step.
			return "", "", "", errors.New("wildcards are not supported")
		}
		unescaped.WriteByte(key[i])
	}
	raw = key[:i]
	if len(raw) == 0 {
		return "", "", "", errors.New("empty component")
	}
	if i < len(key) {
		rest = key[i+1:]
		if len(rest) == 0 {
			return "", "", "", errors.New("the key ends with a dot")
		}
	}
	// `#` alone at the end of a key returns the length of an array, and `#(...)` is a query.
	if raw[0] == '#' && (raw != "#" || len(rest) == 0) {
		return "", "", "", fmt.Errorf("unsupported syntax %q", raw)
	}
	// gjson reads a component made of digits as an array index, ignoring its leading zeros and, on 32-bit platforms,
	// truncating it. The path of the item it selects must contain its index: 1, not 01 or 4294967297.
	if strings.TrimLeft(raw, "0123456789") == "" {
		if n, err := strconv.Atoi(raw); err != nil || strconv.Itoa(n) != raw {
			return "", "", "", fmt.Errorf("unsupported array index %q", raw)
		}
	}
	return raw, unescaped.String(), rest, nil
}

// stepNames appends to names the names of the field steps that aren't in it yet, including the ones of the @dig steps.
func stepNames(steps []keyStep, names []string) []string {
	for _, s := range steps {
		switch s.kind {
		case fieldStep:
			for _, name := range s.names {
				if !slices.Contains(names, name) {
					names = append(names, name)
				}
			}
		case digStep:
			names = stepNames(s.dig, names)
		}
	}
	return names
}

// fieldsBuilder collects the fields of a document while it is indexed. Their values and the end of their paths are
// appended to a single buffer, so that the index stores the fields of a document in two allocations: its data and its
// fields (see index). It is reused from a document to another, so it must not be shared by concurrent indexations.
type fieldsBuilder struct {
	data   []byte
	fields []indexedField
	// key is the position, in the indexed keys, of the key whose values are extracted, and names its step names.
	key   uint32
	names []string
	// path is pre-allocated, so the appends done while walking a document don't need to allocate.
	path []string
	// tooLarge is set when a field doesn't fit in maxDataSize: it isn't appended, nor are the fields that follow.
	tooLarge bool
	// prefixLen is the number of components of the prefix of the key whose values are extracted, which isn't in the
	// path: with it, the length of the path is the nesting of the value.
	prefixLen int
	// tooDeep is set when values aren't indexed because they are nested deeper than maxIndexedDepth, or a key because
	// the document is (see extractKeyFields).
	tooDeep bool
	// budget is the number of bytes that the extraction can still read (see scanBudget), and overBudget is set when it
	// stops because it would exceed it: the values that follow aren't indexed.
	budget     int
	overBudget bool
	// docDepth is the nesting depth of the document, measured once when a key needs it, or -1.
	docDepth int
}

// maxDataSize is the maximum size, in bytes, of the data of a document: its indexed values and the end of their paths.
// The indexed values are usually names and titles, which take a few kilobytes. But a key with @dig finds a value
// nested N levels deep once per level, each time with a path of up to N components: the data grows with the square of
// the nesting depth, and would take gigabytes for a dashboard of a few megabytes. The limit also keeps the offsets of
// the fields far below the 32 bits they are stored in, and the data below the maximum length of a slice on 32-bit
// platforms.
// It is a variable, so it can be lowered in tests.
var maxDataSize = 32 << 20

// reset prepares the builder for the extraction of the values of a document of the given size, which sets its budget.
func (b *fieldsBuilder) reset(docSize int) {
	b.data = b.data[:0]
	b.fields = b.fields[:0]
	if b.path == nil {
		b.path = make([]string, 0, 16)
	}
	b.tooLarge = false
	b.tooDeep = false
	b.budget = scanBudget(docSize)
	b.overBudget = false
	b.docDepth = -1
}

// stopped returns whether the extraction stopped, as the values don't fit in maxDataSize or the budget is exhausted.
func (b *fieldsBuilder) stopped() bool {
	return b.tooLarge || b.overBudget
}

// charge takes the reading of times × size bytes from the budget, and returns false when the budget doesn't allow it.
func (b *fieldsBuilder) charge(size, times int) bool {
	if size > 0 && times > b.budget/size {
		b.budget = 0
		b.overBudget = true
		return false
	}
	b.budget -= size * times
	return true
}

// appendField appends a field made of the value and of the end of its path. Each component of the path is encoded as
// a uvarint: twice the position of the component in the step names of the key plus one when it is one of them, which
// is often the case and saves storing it, otherwise twice its length followed by its bytes.
func (b *fieldsBuilder) appendField(value string, path []string) {
	b.appendKeyField(value, path, b.key)
}

// appendPathlessField appends a field whose path can't be determined.
func (b *fieldsBuilder) appendPathlessField(value string) {
	b.appendKeyField(value, nil, b.key|pathlessField)
}

func (b *fieldsBuilder) appendKeyField(value string, path []string, key uint32) {
	if b.tooLarge {
		return
	}
	start := len(b.data)
	// The value is checked before it is copied, as it can be large. Its path, much smaller, is checked once appended.
	if len(value) > maxDataSize-start {
		b.tooLarge = true
		return
	}
	b.data = append(b.data, value...)
	valueEnd := len(b.data)
	for _, p := range path {
		if i := slices.Index(b.names, p); i >= 0 {
			b.data = binary.AppendUvarint(b.data, uint64(i)<<1|1)
		} else {
			b.data = binary.AppendUvarint(b.data, uint64(len(p))<<1)
			b.data = append(b.data, p...)
		}
	}
	end := len(b.data)
	if end > maxDataSize {
		b.data = b.data[:start]
		b.tooLarge = true
		return
	}
	b.fields = append(b.fields, indexedField{start: uint32(start), valueEnd: uint32(valueEnd), end: uint32(end), key: key}) //nolint:gosec // G115: the offsets don't exceed maxDataSize
}

// nextPathComponent returns the first component of a path encoded by appendField, and the rest of the path.
// names are the step names of the key of the field.
func nextPathComponent(path string, names []string) (string, string) {
	// The uvarint is decoded in a uint64, like it is encoded, so it can't be truncated on 32-bit platforms.
	var x, i uint64
	for shift := 0; ; shift += 7 {
		c := path[i]
		i++
		x |= uint64(c&0x7f) << shift
		if c < 0x80 {
			break
		}
	}
	if x&1 == 1 {
		return names[x>>1], path[i:]
	}
	end := i + x>>1
	return path[i:end], path[end:]
}

// extractKeyFields appends the scalar values selected by the key in the raw document, with the end of their path:
// the path after the prefix of the key, which is the same for every document, so it is not stored.
// key is the position of the key in the indexed keys.
func (b *fieldsBuilder) extractKeyFields(raw rawDocument, key uint32, k indexedKey) {
	b.key, b.names, b.prefixLen = key, k.names, 0
	if b.stopped() {
		return
	}
	switch {
	case k.steps == nil:
		// gjson evaluates the key at once, so its work can't be bounded while it runs: it is charged before, as a read of
		// the document, or a read per level of nesting for a modifier like @dig, which can get its key at every level.
		// The keys using a modifier are skipped for a document nested too deep.
		times := 1
		if hasModifier(k.key) {
			if b.docDepth < 0 {
				b.docDepth = jsonDepth(raw, maxIndexedDepth)
			}
			if b.docDepth > maxIndexedDepth {
				b.tooDeep = true
				return
			}
			times = max(1, b.docDepth)
		}
		if b.charge(len(raw), times) {
			b.recursiveDeepExtractFields(raw.getFields(k.key), 0)
		}
	case k.steps[0].kind == fieldStep:
		// The components of the first step are the prefix of the key. Unlike gjson.ParseBytes, gjson.GetBytes copies
		// only the value they select, not the whole document.
		if b.charge(len(raw), 1) {
			b.prefixLen = len(k.steps[0].names)
			b.extractFields(gjson.GetBytes(raw, k.steps[0].raw), k.steps[1:], b.path[:0], false)
		}
	default:
		// The key starts with # or @dig, so the whole document is walked.
		if b.charge(len(raw), 1) {
			b.extractFields(gjson.ParseBytes(raw), k.steps, b.path[:0], true)
		}
	}
}

// extractFields appends the scalar values selected by the steps in the given value, with their path.
// isRoot is set when gjson evaluates the steps on the value as on a new document, which it does for the document, for
// each item of an array selected by #, and for each value @dig searches its key in. Then, when the value is a scalar,
// gjson evaluates the steps on the first array or object it finds in it, even inside a string, e.g. the key 0 selects
// 1 in "[1]": as the location of such a value can't be represented, it is appended without its path. Otherwise, gjson
// doesn't select anything in a scalar.
// The path is used as a stack: the recursive calls share its backing array, which is safe as it is copied in the
// data when a field is appended.
func (b *fieldsBuilder) extractFields(value gjson.Result, steps []keyStep, path []string, isRoot bool) {
	if b.stopped() || !value.Exists() {
		return
	}
	if len(steps) == 0 {
		b.flattenFields(value, path)
		return
	}
	// The steps left select values inside this one, nested one level deeper at least. In a scalar, gjson can find
	// values inside a string, which extractPathlessFields bounds.
	depth := b.prefixLen + len(path)
	if depth >= maxIndexedDepth && (value.IsArray() || value.IsObject()) {
		b.tooDeep = true
		return
	}
	// The value is read once by the step: its Get, or the iteration over its children.
	if !b.charge(len(value.Raw), 1) {
		return
	}
	step := steps[0]
	if step.kind == digStep {
		// Same as the gjson @dig modifier: the key is searched in the value, then in each of its children, recursively,
		// each of them being a new document.
		b.extractFields(value, step.dig, path, true)
		forEachChild(value, func(name string, child gjson.Result) {
			b.extractFields(child, steps, append(path, name), true)
		})
		return
	}
	isArray := value.IsArray()
	if !isArray && !value.IsObject() {
		if isRoot {
			b.recursiveDeepExtractFields([]gjson.Result{value.Get(step.key)}, depth)
		}
		return
	}
	switch {
	case step.kind == fieldStep:
		b.extractFields(value.Get(step.raw), steps[1:], append(path, step.names...), false)
	case isArray:
		forEachChild(value, func(name string, child gjson.Result) {
			b.extractFields(child, steps[1:], append(path, name), true)
		})
	default:
		// On an object, gjson selects the value of the "#" key.
		b.extractFields(value.Get("#"), steps[1:], append(path, "#"), false)
	}
}

// flattenFields appends every scalar value contained in the given value, with their path.
func (b *fieldsBuilder) flattenFields(value gjson.Result, path []string) {
	if b.stopped() {
		return
	}
	depth := b.prefixLen + len(path)
	if value.IsArray() || value.IsObject() {
		// Its children are nested one level deeper, and iterating over them reads the value.
		if depth >= maxIndexedDepth {
			b.tooDeep = true
			return
		}
		if !b.charge(len(value.Raw), 1) {
			return
		}
		forEachChild(value, func(name string, child gjson.Result) {
			b.flattenFields(child, append(path, name))
		})
		return
	}
	if depth > maxIndexedDepth {
		b.tooDeep = true
		return
	}
	b.appendField(value.String(), path)
}

// recursiveDeepExtractFields appends the scalar values of the given results, without their path.
// It is used for the values whose path can't be determined. depth is the nesting of the results, when it is known, or
// the one of the string gjson found them in.
func (b *fieldsBuilder) recursiveDeepExtractFields(fs []gjson.Result, depth int) {
	for _, f := range fs {
		b.extractPathlessFields(f, depth)
	}
}

// extractPathlessFields appends every scalar value contained in the given value, without their path, in the order of
// the document: the search returns the first field matching the query, so the order must not change from an
// indexation to another, unlike the iteration over a map.
func (b *fieldsBuilder) extractPathlessFields(value gjson.Result, depth int) {
	if b.stopped() || !value.Exists() {
		return
	}
	if value.IsArray() || value.IsObject() {
		if depth >= maxIndexedDepth {
			b.tooDeep = true
			return
		}
		if !b.charge(len(value.Raw), 1) {
			return
		}
		value.ForEach(func(_, child gjson.Result) bool {
			b.extractPathlessFields(child, depth+1)
			return !b.stopped()
		})
		return
	}
	if depth > maxIndexedDepth {
		b.tooDeep = true
		return
	}
	b.appendPathlessField(value.String())
}

// forEachChild calls fn with the name (the key or the index) of each child of an object or an array.
func forEachChild(value gjson.Result, fn func(name string, child gjson.Result)) {
	isArray := value.IsArray()
	if !isArray && !value.IsObject() {
		return
	}
	i := 0
	value.ForEach(func(key, child gjson.Result) bool {
		name := key.String()
		if isArray {
			name = strconv.Itoa(i)
			i++
		}
		fn(name, child)
		return true
	})
}
