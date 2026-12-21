package jsonschema

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

const maxValidationDepth = 256

// unsupportedKeywords are assertions this package does not enforce. Compile
// refuses them: accepting one would report output that violates it as valid.
var unsupportedKeywords = []string{
	"$dynamicRef", "$recursiveRef", "additionalItems", "contains", "dependencies",
	"dependentRequired", "dependentSchemas", "else", "if", "maxContains", "minContains",
	"patternProperties", "propertyNames", "then", "unevaluatedItems", "unevaluatedProperties",
}

// errEvaluationAborted marks a depth or cycle stop: the value was neither
// accepted nor rejected, so not/oneOf/anyOf must not read it as a mismatch.
var errEvaluationAborted = errors.New("schema evaluation aborted")

type Schema struct {
	root *schemaNode
	defs map[string]*schemaNode
}

type schemaNode struct {
	boolSchema           *bool
	ref                  string
	refTarget            *schemaNode
	types                []string
	hasEnum              bool
	enumVals             []any
	hasConst             bool
	constVal             any
	properties           map[string]*schemaNode
	propertyOrder        []string
	required             []string
	additionalProperties *schemaNode
	minProperties        *int
	maxProperties        *int
	itemsSingle          *schemaNode
	itemsTuple           []*schemaNode
	prefixItems          []*schemaNode
	minItems             *int
	maxItems             *int
	uniqueItems          bool
	minimum              *big.Rat
	maximum              *big.Rat
	exclusiveMinimum     *big.Rat
	exclusiveMaximum     *big.Rat
	exclusiveMinimumBool bool
	exclusiveMaximumBool bool
	multipleOf           *big.Rat
	minLength            *int
	maxLength            *int
	pattern              *regexp.Regexp
	patternRaw           string
	allOf                []*schemaNode
	anyOf                []*schemaNode
	oneOf                []*schemaNode
	not                  *schemaNode
}

type activeRef struct {
	node *schemaNode
	path string
}

// evaluation is the state of one validation run. A path names exactly one value,
// so finished $ref results are reused instead of re-walking shared definitions.
type evaluation struct {
	active map[activeRef]bool
	done   map[activeRef]error
}

type compiler struct {
	defs     map[string]*schemaNode
	allNodes []*schemaNode
}

func Compile(raw []byte) (*Schema, error) {
	val, err := decodeJSONValue(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid schema JSON: %w", err)
	}
	c := &compiler{defs: map[string]*schemaNode{}}
	root, err := c.compileNode(val, "#")
	if err != nil {
		return nil, err
	}
	for _, n := range c.allNodes {
		if n.ref == "" {
			continue
		}
		target, ok := c.defs[n.ref]
		if !ok {
			return nil, fmt.Errorf("unresolved $ref %q", n.ref)
		}
		n.refTarget = target
	}
	return &Schema{root: root, defs: c.defs}, nil
}

func ExtractJSON(text string) (string, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return "", errors.New("response is empty and not valid JSON")
	}
	if json.Valid([]byte(trimmed)) {
		return trimmed, nil
	}
	if extracted, ok := extractFencedJSON(text); ok {
		return extracted, nil
	}
	return "", errors.New("response is not valid JSON")
}

func extractFencedJSON(text string) (string, bool) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		fenceLen := leadingBackticks(trimmed)
		if fenceLen < 3 {
			continue
		}
		info := strings.TrimSpace(trimmed[fenceLen:])
		if info != "" && !strings.EqualFold(info, "json") {
			for j := i + 1; j < len(lines); j++ {
				if isClosingFence(lines[j], fenceLen) {
					i = j
					break
				}
			}
			continue
		}
		var body []string
		closed := false
		for j := i + 1; j < len(lines); j++ {
			if isClosingFence(lines[j], fenceLen) {
				i = j
				closed = true
				break
			}
			body = append(body, lines[j])
		}
		if !closed {
			continue
		}
		candidate := strings.TrimSpace(strings.Join(body, "\n"))
		if candidate != "" && json.Valid([]byte(candidate)) {
			return candidate, true
		}
	}
	return "", false
}

func leadingBackticks(s string) int {
	n := 0
	for n < len(s) && s[n] == '`' {
		n++
	}
	return n
}

func isClosingFence(line string, minLen int) bool {
	trimmed := strings.TrimSpace(line)
	n := leadingBackticks(trimmed)
	return n >= minLen && n == len(trimmed)
}

func (s *Schema) ValidateBytes(data []byte) error {
	if s == nil || s.root == nil {
		return errors.New("schema is nil")
	}
	val, err := decodeJSONValue(data)
	if err != nil {
		return fmt.Errorf("$: invalid JSON: %w", err)
	}
	return validateNode(s.root, val, "$", &evaluation{active: map[activeRef]bool{}, done: map[activeRef]error{}}, 0)
}

func (s *Schema) ValidateText(text string) (string, error) {
	if s == nil || s.root == nil {
		return "", errors.New("schema is nil")
	}
	extracted, err := ExtractJSON(text)
	if err != nil {
		return "", err
	}
	if err := s.ValidateBytes([]byte(extracted)); err != nil {
		return "", err
	}
	return extracted, nil
}

func decodeJSONValue(raw []byte) (any, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, errors.New("empty JSON input")
	}
	if !json.Valid(trimmed) {
		return nil, errors.New("malformed JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	var val any
	if err := dec.Decode(&val); err != nil {
		return nil, err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, errors.New("unexpected trailing JSON data")
	}
	return val, nil
}

func (c *compiler) compileNode(raw any, pointer string) (*schemaNode, error) {
	node := &schemaNode{}
	c.defs[pointer] = node
	c.allNodes = append(c.allNodes, node)

	switch v := raw.(type) {
	case bool:
		b := v
		node.boolSchema = &b
		return node, nil
	case map[string]any:
		return c.compileObjectNode(node, v, pointer)
	default:
		return nil, fmt.Errorf("%s: schema must be an object or boolean", pointer)
	}
}

func (c *compiler) compileObjectNode(node *schemaNode, obj map[string]any, pointer string) (*schemaNode, error) {
	for _, keyword := range unsupportedKeywords {
		if _, ok := obj[keyword]; ok {
			return nil, fmt.Errorf("%s/%s: unsupported keyword", pointer, keyword)
		}
	}
	if rawDefs, ok := obj["$defs"]; ok {
		if err := c.compileDefsMap(rawDefs, pointer+"/$defs"); err != nil {
			return nil, err
		}
	}
	if rawDefs, ok := obj["definitions"]; ok {
		if err := c.compileDefsMap(rawDefs, pointer+"/definitions"); err != nil {
			return nil, err
		}
	}
	if rawRef, ok := obj["$ref"]; ok {
		ref, ok := rawRef.(string)
		if !ok || strings.TrimSpace(ref) == "" {
			return nil, fmt.Errorf("%s/$ref: must be a non-empty string", pointer)
		}
		if ref != "#" && !strings.HasPrefix(ref, "#/") {
			return nil, fmt.Errorf("%s/$ref: unsupported external reference %q", pointer, ref)
		}
		node.ref = ref
	}
	if rawType, ok := obj["type"]; ok {
		types, err := parseSchemaTypes(rawType, pointer+"/type")
		if err != nil {
			return nil, err
		}
		node.types = types
	}
	if rawEnum, ok := obj["enum"]; ok {
		arr, ok := rawEnum.([]any)
		if !ok {
			return nil, fmt.Errorf("%s/enum: must be an array", pointer)
		}
		node.hasEnum = true
		node.enumVals = arr
	}
	if rawConst, ok := obj["const"]; ok {
		node.hasConst = true
		node.constVal = rawConst
	}
	if rawProps, ok := obj["properties"]; ok {
		propsMap, ok := rawProps.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s/properties: must be an object", pointer)
		}
		node.properties = make(map[string]*schemaNode, len(propsMap))
		node.propertyOrder = make([]string, 0, len(propsMap))
		for k := range propsMap {
			node.propertyOrder = append(node.propertyOrder, k)
		}
		sort.Strings(node.propertyOrder)
		for _, k := range node.propertyOrder {
			sub, err := c.compileNode(propsMap[k], pointer+"/properties/"+escapeJSONPointer(k))
			if err != nil {
				return nil, err
			}
			node.properties[k] = sub
		}
	}
	if rawReq, ok := obj["required"]; ok {
		arr, ok := rawReq.([]any)
		if !ok {
			return nil, fmt.Errorf("%s/required: must be an array", pointer)
		}
		node.required = make([]string, 0, len(arr))
		for i, item := range arr {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("%s/required/%d: must be a string", pointer, i)
			}
			node.required = append(node.required, s)
		}
	}
	if rawAdd, ok := obj["additionalProperties"]; ok {
		sub, err := c.compileNode(rawAdd, pointer+"/additionalProperties")
		if err != nil {
			return nil, err
		}
		node.additionalProperties = sub
	}
	if rawVal, ok := obj["minProperties"]; ok {
		n, err := parseNonNegInt(rawVal, pointer+"/minProperties")
		if err != nil {
			return nil, err
		}
		node.minProperties = &n
	}
	if rawVal, ok := obj["maxProperties"]; ok {
		n, err := parseNonNegInt(rawVal, pointer+"/maxProperties")
		if err != nil {
			return nil, err
		}
		node.maxProperties = &n
	}
	if rawItems, ok := obj["items"]; ok {
		switch itemsVal := rawItems.(type) {
		case []any:
			node.itemsTuple = make([]*schemaNode, 0, len(itemsVal))
			for i, item := range itemsVal {
				sub, err := c.compileNode(item, pointer+"/items/"+strconv.Itoa(i))
				if err != nil {
					return nil, err
				}
				node.itemsTuple = append(node.itemsTuple, sub)
			}
		default:
			sub, err := c.compileNode(rawItems, pointer+"/items")
			if err != nil {
				return nil, err
			}
			node.itemsSingle = sub
		}
	}
	if rawPrefix, ok := obj["prefixItems"]; ok {
		arr, ok := rawPrefix.([]any)
		if !ok {
			return nil, fmt.Errorf("%s/prefixItems: must be an array", pointer)
		}
		node.prefixItems = make([]*schemaNode, 0, len(arr))
		for i, item := range arr {
			sub, err := c.compileNode(item, pointer+"/prefixItems/"+strconv.Itoa(i))
			if err != nil {
				return nil, err
			}
			node.prefixItems = append(node.prefixItems, sub)
		}
	}
	if rawVal, ok := obj["minItems"]; ok {
		n, err := parseNonNegInt(rawVal, pointer+"/minItems")
		if err != nil {
			return nil, err
		}
		node.minItems = &n
	}
	if rawVal, ok := obj["maxItems"]; ok {
		n, err := parseNonNegInt(rawVal, pointer+"/maxItems")
		if err != nil {
			return nil, err
		}
		node.maxItems = &n
	}
	if rawVal, ok := obj["uniqueItems"]; ok {
		b, ok := rawVal.(bool)
		if !ok {
			return nil, fmt.Errorf("%s/uniqueItems: must be a boolean", pointer)
		}
		node.uniqueItems = b
	}
	if rawVal, ok := obj["minimum"]; ok {
		r, err := parseNumberRat(rawVal, pointer+"/minimum")
		if err != nil {
			return nil, err
		}
		node.minimum = r
	}
	if rawVal, ok := obj["maximum"]; ok {
		r, err := parseNumberRat(rawVal, pointer+"/maximum")
		if err != nil {
			return nil, err
		}
		node.maximum = r
	}
	if rawVal, ok := obj["exclusiveMinimum"]; ok {
		switch v := rawVal.(type) {
		case bool:
			node.exclusiveMinimumBool = v
		default:
			r, err := parseNumberRat(rawVal, pointer+"/exclusiveMinimum")
			if err != nil {
				return nil, err
			}
			node.exclusiveMinimum = r
		}
	}
	if rawVal, ok := obj["exclusiveMaximum"]; ok {
		switch v := rawVal.(type) {
		case bool:
			node.exclusiveMaximumBool = v
		default:
			r, err := parseNumberRat(rawVal, pointer+"/exclusiveMaximum")
			if err != nil {
				return nil, err
			}
			node.exclusiveMaximum = r
		}
	}
	if rawVal, ok := obj["multipleOf"]; ok {
		r, err := parseNumberRat(rawVal, pointer+"/multipleOf")
		if err != nil {
			return nil, err
		}
		if r.Sign() <= 0 {
			return nil, fmt.Errorf("%s/multipleOf: must be greater than 0", pointer)
		}
		node.multipleOf = r
	}
	if rawVal, ok := obj["minLength"]; ok {
		n, err := parseNonNegInt(rawVal, pointer+"/minLength")
		if err != nil {
			return nil, err
		}
		node.minLength = &n
	}
	if rawVal, ok := obj["maxLength"]; ok {
		n, err := parseNonNegInt(rawVal, pointer+"/maxLength")
		if err != nil {
			return nil, err
		}
		node.maxLength = &n
	}
	if rawVal, ok := obj["pattern"]; ok {
		s, ok := rawVal.(string)
		if !ok {
			return nil, fmt.Errorf("%s/pattern: must be a string", pointer)
		}
		re, err := regexp.Compile(s)
		if err != nil {
			return nil, fmt.Errorf("%s/pattern: invalid regexp %q: %w", pointer, s, err)
		}
		node.pattern = re
		node.patternRaw = s
	}
	if rawVal, ok := obj["allOf"]; ok {
		list, err := c.compileSchemaList(rawVal, pointer+"/allOf")
		if err != nil {
			return nil, err
		}
		node.allOf = list
	}
	if rawVal, ok := obj["anyOf"]; ok {
		list, err := c.compileSchemaList(rawVal, pointer+"/anyOf")
		if err != nil {
			return nil, err
		}
		node.anyOf = list
	}
	if rawVal, ok := obj["oneOf"]; ok {
		list, err := c.compileSchemaList(rawVal, pointer+"/oneOf")
		if err != nil {
			return nil, err
		}
		node.oneOf = list
	}
	if rawVal, ok := obj["not"]; ok {
		sub, err := c.compileNode(rawVal, pointer+"/not")
		if err != nil {
			return nil, err
		}
		node.not = sub
	}
	return node, nil
}

func (c *compiler) compileDefsMap(raw any, pointer string) error {
	m, ok := raw.(map[string]any)
	if !ok {
		return fmt.Errorf("%s: must be an object", pointer)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if _, err := c.compileNode(m[k], pointer+"/"+escapeJSONPointer(k)); err != nil {
			return err
		}
	}
	return nil
}

func (c *compiler) compileSchemaList(raw any, pointer string) ([]*schemaNode, error) {
	arr, ok := raw.([]any)
	if !ok || len(arr) == 0 {
		return nil, fmt.Errorf("%s: must be a non-empty array", pointer)
	}
	list := make([]*schemaNode, 0, len(arr))
	for i, item := range arr {
		sub, err := c.compileNode(item, pointer+"/"+strconv.Itoa(i))
		if err != nil {
			return nil, err
		}
		list = append(list, sub)
	}
	return list, nil
}

func escapeJSONPointer(token string) string {
	token = strings.ReplaceAll(token, "~", "~0")
	return strings.ReplaceAll(token, "/", "~1")
}

func parseSchemaTypes(raw any, pointer string) ([]string, error) {
	switch v := raw.(type) {
	case string:
		if !isValidSchemaType(v) {
			return nil, fmt.Errorf("%s: unknown type %q", pointer, v)
		}
		return []string{v}, nil
	case []any:
		if len(v) == 0 {
			return nil, fmt.Errorf("%s: type array must not be empty", pointer)
		}
		out := make([]string, 0, len(v))
		for i, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("%s/%d: must be a string", pointer, i)
			}
			if !isValidSchemaType(s) {
				return nil, fmt.Errorf("%s/%d: unknown type %q", pointer, i, s)
			}
			out = append(out, s)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("%s: must be a string or array of strings", pointer)
	}
}

func isValidSchemaType(t string) bool {
	switch t {
	case "object", "array", "string", "number", "integer", "boolean", "null":
		return true
	default:
		return false
	}
}

func parseNonNegInt(raw any, pointer string) (int, error) {
	num, ok := raw.(json.Number)
	if !ok {
		return 0, fmt.Errorf("%s: must be a non-negative integer", pointer)
	}
	r, ok := new(big.Rat).SetString(string(num))
	if !ok || !r.IsInt() || r.Sign() < 0 {
		return 0, fmt.Errorf("%s: must be a non-negative integer", pointer)
	}
	iv := r.Num()
	if !iv.IsInt64() {
		return 0, fmt.Errorf("%s: integer out of range", pointer)
	}
	v := iv.Int64()
	if v > math.MaxInt {
		return 0, fmt.Errorf("%s: integer out of range", pointer)
	}
	return int(v), nil
}

func parseNumberRat(raw any, pointer string) (*big.Rat, error) {
	num, ok := raw.(json.Number)
	if !ok {
		return nil, fmt.Errorf("%s: must be a number", pointer)
	}
	r, ok := new(big.Rat).SetString(string(num))
	if !ok {
		return nil, fmt.Errorf("%s: invalid number %q", pointer, string(num))
	}
	return r, nil
}

func validateNode(n *schemaNode, val any, path string, eval *evaluation, depth int) error {
	if depth > maxValidationDepth {
		return fmt.Errorf("%s: maximum schema validation depth exceeded: %w", path, errEvaluationAborted)
	}
	if n.boolSchema != nil {
		if *n.boolSchema {
			return nil
		}
		return fmt.Errorf("%s: value rejected by false schema", path)
	}
	if n.refTarget != nil {
		key := activeRef{node: n.refTarget, path: path}
		if eval.active[key] {
			return fmt.Errorf("%s: cyclic $ref %q: %w", path, n.ref, errEvaluationAborted)
		}
		err, finished := eval.done[key]
		if !finished {
			eval.active[key] = true
			err = validateNode(n.refTarget, val, path, eval, depth+1)
			delete(eval.active, key)
			if !errors.Is(err, errEvaluationAborted) {
				eval.done[key] = err
			}
		}
		if err != nil {
			return err
		}
	}
	if len(n.types) > 0 {
		matched := false
		for _, t := range n.types {
			if matchesType(val, t) {
				matched = true
				break
			}
		}
		if !matched {
			if len(n.types) == 1 {
				return fmt.Errorf("%s: expected %s, got %s", path, n.types[0], jsonTypeName(val))
			}
			return fmt.Errorf("%s: expected one of [%s], got %s", path, strings.Join(n.types, ", "), jsonTypeName(val))
		}
	}
	if n.hasConst && !jsonDeepEqual(val, n.constVal) {
		return fmt.Errorf("%s: value does not match const", path)
	}
	if n.hasEnum {
		matched := false
		for _, candidate := range n.enumVals {
			if jsonDeepEqual(val, candidate) {
				matched = true
				break
			}
		}
		if !matched {
			return fmt.Errorf("%s: value is not in enum", path)
		}
	}
	switch v := val.(type) {
	case map[string]any:
		if err := validateObject(n, v, path, eval, depth); err != nil {
			return err
		}
	case []any:
		if err := validateArray(n, v, path, eval, depth); err != nil {
			return err
		}
	case string:
		if err := validateString(n, v, path); err != nil {
			return err
		}
	case json.Number:
		if err := validateNumber(n, v, path); err != nil {
			return err
		}
	}
	for _, sub := range n.allOf {
		if err := validateNode(sub, val, path, eval, depth+1); err != nil {
			return err
		}
	}
	if len(n.anyOf) > 0 {
		var firstErr, aborted error
		matched := false
		for _, sub := range n.anyOf {
			err := validateNode(sub, val, path, eval, depth+1)
			if err == nil {
				matched = true
				break
			}
			if errors.Is(err, errEvaluationAborted) {
				aborted = err
			}
			if firstErr == nil {
				firstErr = err
			}
		}
		if !matched && aborted != nil {
			return aborted
		}
		if !matched {
			return fmt.Errorf("%s: value did not match anyOf (%v)", path, firstErr)
		}
	}
	if len(n.oneOf) > 0 {
		matches := 0
		for _, sub := range n.oneOf {
			err := validateNode(sub, val, path, eval, depth+1)
			if errors.Is(err, errEvaluationAborted) {
				return err
			}
			if err == nil {
				matches++
			}
		}
		if matches == 0 {
			return fmt.Errorf("%s: value did not match any schema in oneOf", path)
		}
		if matches > 1 {
			return fmt.Errorf("%s: value matched %d schemas in oneOf, expected 1", path, matches)
		}
	}
	if n.not != nil {
		err := validateNode(n.not, val, path, eval, depth+1)
		if errors.Is(err, errEvaluationAborted) {
			return err
		}
		if err == nil {
			return fmt.Errorf("%s: value must not match schema in not", path)
		}
	}
	return nil
}

func validateObject(n *schemaNode, obj map[string]any, path string, eval *evaluation, depth int) error {
	if n.minProperties != nil && len(obj) < *n.minProperties {
		return fmt.Errorf("%s: expected at least %d properties, got %d", path, *n.minProperties, len(obj))
	}
	if n.maxProperties != nil && len(obj) > *n.maxProperties {
		return fmt.Errorf("%s: expected at most %d properties, got %d", path, *n.maxProperties, len(obj))
	}
	for _, req := range n.required {
		if _, exists := obj[req]; !exists {
			return fmt.Errorf("%s: missing required property %q", path, req)
		}
	}
	for _, k := range n.propertyOrder {
		if v, exists := obj[k]; exists {
			if err := validateNode(n.properties[k], v, formatPropPath(path, k), eval, depth+1); err != nil {
				return err
			}
		}
	}
	if n.additionalProperties != nil {
		extraKeys := make([]string, 0)
		for k := range obj {
			if _, declared := n.properties[k]; !declared {
				extraKeys = append(extraKeys, k)
			}
		}
		sort.Strings(extraKeys)
		for _, k := range extraKeys {
			propPath := formatPropPath(path, k)
			if n.additionalProperties.boolSchema != nil && !*n.additionalProperties.boolSchema {
				return fmt.Errorf("%s: additional property %q is not allowed", propPath, k)
			}
			if err := validateNode(n.additionalProperties, obj[k], propPath, eval, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateArray(n *schemaNode, arr []any, path string, eval *evaluation, depth int) error {
	if n.minItems != nil && len(arr) < *n.minItems {
		return fmt.Errorf("%s: expected at least %d items, got %d", path, *n.minItems, len(arr))
	}
	if n.maxItems != nil && len(arr) > *n.maxItems {
		return fmt.Errorf("%s: expected at most %d items, got %d", path, *n.maxItems, len(arr))
	}
	if n.uniqueItems {
		for i := 0; i < len(arr); i++ {
			for j := i + 1; j < len(arr); j++ {
				if jsonDeepEqual(arr[i], arr[j]) {
					return fmt.Errorf("%s[%d]: duplicate item violates uniqueItems", path, j)
				}
			}
		}
	}
	if len(n.prefixItems) > 0 {
		for i := 0; i < len(arr) && i < len(n.prefixItems); i++ {
			itemPath := fmt.Sprintf("%s[%d]", path, i)
			if err := validateNode(n.prefixItems[i], arr[i], itemPath, eval, depth+1); err != nil {
				return err
			}
		}
		if n.itemsSingle != nil {
			for i := len(n.prefixItems); i < len(arr); i++ {
				itemPath := fmt.Sprintf("%s[%d]", path, i)
				if err := validateNode(n.itemsSingle, arr[i], itemPath, eval, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if len(n.itemsTuple) > 0 {
		for i := 0; i < len(arr) && i < len(n.itemsTuple); i++ {
			itemPath := fmt.Sprintf("%s[%d]", path, i)
			if err := validateNode(n.itemsTuple[i], arr[i], itemPath, eval, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if n.itemsSingle != nil {
		for i, item := range arr {
			itemPath := fmt.Sprintf("%s[%d]", path, i)
			if err := validateNode(n.itemsSingle, item, itemPath, eval, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateString(n *schemaNode, s string, path string) error {
	length := utf8.RuneCountInString(s)
	if n.minLength != nil && length < *n.minLength {
		return fmt.Errorf("%s: expected string length >= %d, got %d", path, *n.minLength, length)
	}
	if n.maxLength != nil && length > *n.maxLength {
		return fmt.Errorf("%s: expected string length <= %d, got %d", path, *n.maxLength, length)
	}
	if n.pattern != nil && !n.pattern.MatchString(s) {
		return fmt.Errorf("%s: string does not match pattern %q", path, n.patternRaw)
	}
	return nil
}

func validateNumber(n *schemaNode, num json.Number, path string) error {
	r, ok := new(big.Rat).SetString(string(num))
	if !ok {
		return fmt.Errorf("%s: invalid number %q", path, string(num))
	}
	if n.minimum != nil {
		cmp := r.Cmp(n.minimum)
		if n.exclusiveMinimumBool {
			if cmp <= 0 {
				return fmt.Errorf("%s: expected number > %s, got %s", path, formatRat(n.minimum), string(num))
			}
		} else if cmp < 0 {
			return fmt.Errorf("%s: expected number >= %s, got %s", path, formatRat(n.minimum), string(num))
		}
	}
	if n.maximum != nil {
		cmp := r.Cmp(n.maximum)
		if n.exclusiveMaximumBool {
			if cmp >= 0 {
				return fmt.Errorf("%s: expected number < %s, got %s", path, formatRat(n.maximum), string(num))
			}
		} else if cmp > 0 {
			return fmt.Errorf("%s: expected number <= %s, got %s", path, formatRat(n.maximum), string(num))
		}
	}
	if n.exclusiveMinimum != nil && r.Cmp(n.exclusiveMinimum) <= 0 {
		return fmt.Errorf("%s: expected number > %s, got %s", path, formatRat(n.exclusiveMinimum), string(num))
	}
	if n.exclusiveMaximum != nil && r.Cmp(n.exclusiveMaximum) >= 0 {
		return fmt.Errorf("%s: expected number < %s, got %s", path, formatRat(n.exclusiveMaximum), string(num))
	}
	if n.multipleOf != nil {
		quotient := new(big.Rat).Quo(r, n.multipleOf)
		if !quotient.IsInt() {
			return fmt.Errorf("%s: expected number to be a multiple of %s, got %s", path, formatRat(n.multipleOf), string(num))
		}
	}
	return nil
}

func formatRat(r *big.Rat) string {
	if r.IsInt() {
		return r.Num().String()
	}
	f, _ := r.Float64()
	return strconv.FormatFloat(f, 'g', -1, 64)
}

func matchesType(val any, expected string) bool {
	switch expected {
	case "null":
		return val == nil
	case "boolean":
		_, ok := val.(bool)
		return ok
	case "string":
		_, ok := val.(string)
		return ok
	case "array":
		_, ok := val.([]any)
		return ok
	case "object":
		_, ok := val.(map[string]any)
		return ok
	case "number":
		_, ok := val.(json.Number)
		return ok
	case "integer":
		num, ok := val.(json.Number)
		if !ok {
			return false
		}
		r, ok := new(big.Rat).SetString(string(num))
		return ok && r.IsInt()
	default:
		return false
	}
}

func jsonTypeName(val any) string {
	switch val.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case string:
		return "string"
	case json.Number:
		return "number"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	default:
		return fmt.Sprintf("%T", val)
	}
}

func jsonDeepEqual(a, b any) bool {
	switch av := a.(type) {
	case nil:
		return b == nil
	case bool:
		bv, ok := b.(bool)
		return ok && av == bv
	case string:
		bv, ok := b.(string)
		return ok && av == bv
	case json.Number:
		bv, ok := b.(json.Number)
		if !ok {
			return false
		}
		ar, aok := new(big.Rat).SetString(string(av))
		br, bok := new(big.Rat).SetString(string(bv))
		if aok && bok {
			return ar.Cmp(br) == 0
		}
		return string(av) == string(bv)
	case []any:
		bv, ok := b.([]any)
		if !ok || len(av) != len(bv) {
			return false
		}
		for i := range av {
			if !jsonDeepEqual(av[i], bv[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		bv, ok := b.(map[string]any)
		if !ok || len(av) != len(bv) {
			return false
		}
		for k, v := range av {
			other, exists := bv[k]
			if !exists || !jsonDeepEqual(v, other) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func formatPropPath(base, key string) string {
	if isSimpleIdentifier(key) {
		return base + "." + key
	}
	return fmt.Sprintf("%s[%q]", base, key)
}

func isSimpleIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
		isDigit := c >= '0' && c <= '9'
		if i == 0 {
			if !isLetter {
				return false
			}
		} else if !isLetter && !isDigit && c != '-' {
			return false
		}
	}
	return true
}
