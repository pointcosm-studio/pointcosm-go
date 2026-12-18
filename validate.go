package pointcosm

import (
	"encoding/json"
	"errors"
	"math"
	"sync"
)

// schema is the part of a contract schema that the runtime checks.
type schema struct {
	Ref                  string             `json:"$ref"`
	Type                 string             `json:"type"`
	Const                *any               `json:"const"`
	Enum                 []any              `json:"enum"`
	Required             []string           `json:"required"`
	AnyOf                []*schema          `json:"anyOf"`
	Items                *schema            `json:"items"`
	PrefixItems          []*schema          `json:"prefixItems"`
	Properties           map[string]*schema `json:"properties"`
	AdditionalProperties *schema            `json:"additionalProperties"`
}

type operation struct {
	Method string  `json:"method"`
	Path   string  `json:"path"`
	Retry  bool    `json:"retry"`
	Meta   bool    `json:"meta"`
	Data   *schema `json:"data"`
}

type contractData struct {
	Operations map[string]*operation `json:"operations"`
	Schemas    map[string]*schema    `json:"schemas"`
}

var loadContract = sync.OnceValue(func() *contractData {
	var data contractData
	if err := json.Unmarshal([]byte(contractJSON), &data); err != nil {
		panic("pointcosm: generated contract data is invalid: " + err.Error())
	}
	return &data
})

var errInvalid = errors.New("value does not match its schema")

func isInteger(value any) bool {
	number, ok := value.(json.Number)
	if !ok {
		return false
	}
	float, err := number.Float64()
	return err == nil && float == math.Trunc(float) && !math.IsInf(float, 0)
}

func matchesType(name string, value any) bool {
	switch name {
	case "null":
		return value == nil
	case "string":
		_, ok := value.(string)
		return ok
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "integer":
		return isInteger(value)
	case "number":
		_, ok := value.(json.Number)
		return ok
	case "array":
		_, ok := value.([]any)
		return ok
	case "object":
		_, ok := value.(map[string]any)
		return ok
	}
	return false
}

// validate checks a value decoded with json.Decoder.UseNumber against a schema. Unknown
// object properties pass; a missing required field or an unknown closed enum value fails.
func validate(node *schema, value any, schemas map[string]*schema) error {
	if node.Ref != "" {
		target := schemas[node.Ref]
		if target == nil {
			return errInvalid
		}
		return validate(target, value, schemas)
	}
	if node.AnyOf != nil {
		for _, branch := range node.AnyOf {
			if validate(branch, value, schemas) == nil {
				return nil
			}
		}
		return errInvalid
	}
	if node.Type != "" && !matchesType(node.Type, value) {
		return errInvalid
	}
	if node.Const != nil && value != *node.Const {
		return errInvalid
	}
	if node.Enum != nil {
		found := false
		for _, allowed := range node.Enum {
			found = found || value == allowed
		}
		if !found {
			return errInvalid
		}
	}
	switch typed := value.(type) {
	case []any:
		if node.PrefixItems != nil {
			if len(typed) != len(node.PrefixItems) {
				return errInvalid
			}
			for index, elemSchema := range node.PrefixItems {
				if err := validate(elemSchema, typed[index], schemas); err != nil {
					return err
				}
			}
		}
		if node.Items != nil {
			for _, item := range typed {
				if err := validate(node.Items, item, schemas); err != nil {
					return err
				}
			}
		}
	case map[string]any:
		for _, name := range node.Required {
			if _, ok := typed[name]; !ok {
				return errInvalid
			}
		}
		for name, child := range typed {
			property := node.Properties[name]
			if property == nil {
				property = node.AdditionalProperties
			}
			if property != nil {
				if err := validate(property, child, schemas); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
