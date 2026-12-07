//go:build miniapps

package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
)

// ValidateJSONType checks the supported subset of JSON Schema used by output contracts.
func ValidateJSONType(value any, schema map[string]any) error {
	if len(schema) == 0 {
		return nil
	}
	typeName, _ := schema["type"].(string)
	if typeName != "" && !jsonTypeMatches(value, typeName) {
		return fmt.Errorf("value does not match JSON type %q", typeName)
	}
	if required, ok := schema["required"].([]any); ok {
		object, objectOK := value.(map[string]any)
		if !objectOK {
			return errors.New("required fields require an object")
		}
		for _, item := range required {
			name, _ := item.(string)
			if name == "" {
				continue
			}
			if _, exists := object[name]; !exists {
				return fmt.Errorf("required field %q is missing", name)
			}
		}
	}
	if enum, ok := schema["enum"].([]any); ok && !ContainsJSON(enum, value) {
		return errors.New("value is not in the schema enum")
	}
	if numeric, ok := JSONNumber(value); ok {
		if minimum, ok := JSONNumber(schema["minimum"]); ok && numeric < minimum {
			return errors.New("value is below the schema minimum")
		}
		if maximum, ok := JSONNumber(schema["maximum"]); ok && numeric > maximum {
			return errors.New("value exceeds the schema maximum")
		}
	}
	if text, ok := value.(string); ok {
		if minimum, ok := JSONNumber(schema["minLength"]); ok && len([]rune(text)) < int(minimum) {
			return errors.New("string is shorter than schema minLength")
		}
		if maximum, ok := JSONNumber(schema["maxLength"]); ok && len([]rune(text)) > int(maximum) {
			return errors.New("string is longer than schema maxLength")
		}
	}
	if object, ok := value.(map[string]any); ok {
		if properties, ok := schema["properties"].(map[string]any); ok {
			for name, rawChildSchema := range properties {
				child, exists := object[name]
				if !exists {
					continue
				}
				childSchema, ok := rawChildSchema.(map[string]any)
				if !ok {
					return fmt.Errorf("schema property %q must be an object", name)
				}
				if err := ValidateJSONType(child, childSchema); err != nil {
					return fmt.Errorf("property %q: %w", name, err)
				}
			}
		}
	}
	reflected := reflect.ValueOf(value)
	if reflected.IsValid() && (reflected.Kind() == reflect.Array || reflected.Kind() == reflect.Slice) {
		if rawItems, exists := schema["items"]; exists {
			itemSchema, ok := rawItems.(map[string]any)
			if !ok {
				return errors.New("schema items must be an object")
			}
			for index := 0; index < reflected.Len(); index++ {
				if err := ValidateJSONType(reflected.Index(index).Interface(), itemSchema); err != nil {
					return fmt.Errorf("item %d: %w", index, err)
				}
			}
		}
	}
	return nil
}

func jsonTypeMatches(value any, typeName string) bool {
	switch typeName {
	case "null":
		return value == nil
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "string":
		_, ok := value.(string)
		return ok
	case "number":
		_, ok := JSONNumber(value)
		return ok
	case "integer":
		n, ok := JSONNumber(value)
		return ok && n == math.Trunc(n)
	case "array":
		reflected := reflect.ValueOf(value)
		return reflected.IsValid() && (reflected.Kind() == reflect.Array || reflected.Kind() == reflect.Slice)
	case "object":
		reflected := reflect.ValueOf(value)
		return reflected.IsValid() && reflected.Kind() == reflect.Map
	default:
		return false
	}
}

// JSONNumber converts a numeric JSON value to a float64.
func JSONNumber(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, !math.IsNaN(typed) && !math.IsInf(typed, 0)
	case float32:
		return float64(typed), !math.IsNaN(float64(typed)) && !math.IsInf(float64(typed), 0)
	case int:
		return float64(typed), true
	case int8:
		return float64(typed), true
	case int16:
		return float64(typed), true
	case int32:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case uint:
		return float64(typed), true
	case uint8:
		return float64(typed), true
	case uint16:
		return float64(typed), true
	case uint32:
		return float64(typed), true
	case uint64:
		return float64(typed), true
	case json.Number:
		parsed, err := strconv.ParseFloat(string(typed), 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

// ContainsJSON compares values by their JSON representation.
func ContainsJSON(items []any, value any) bool {
	target, err := json.Marshal(value)
	if err != nil {
		return false
	}
	for _, item := range items {
		raw, err := json.Marshal(item)
		if err == nil && string(raw) == string(target) {
			return true
		}
	}
	return false
}
